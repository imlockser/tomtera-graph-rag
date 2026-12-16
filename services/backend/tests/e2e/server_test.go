package e2e_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"backend/internal/database"
	"backend/internal/models"
	"backend/tests/internal/testsupport"

	"github.com/dbos-inc/dbos-transact-golang/dbos"
)

const (
	firstID   = "9be5235e-c0d5-49df-aa72-2e5a56fcf39e"
	secondID  = "8be5235e-c0d5-49df-aa72-2e5a56fcf39e"
	otherID   = "7be5235e-c0d5-49df-aa72-2e5a56fcf39e"
	failureID = "6be5235e-c0d5-49df-aa72-2e5a56fcf39e"
)

func TestConversationLifecycle(t *testing.T) {
	if testing.Short() {
		t.Skip("backend E2E tests require Docker")
	}
	binary := filepath.Join(t.TempDir(), "backend")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", binary, "./cmd/server")
	build.Dir = "../.."
	if logs, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build backend: %v\n%s", err, logs)
	}

	dsn, pool := testsupport.StartPostgres(t, os.DirFS("../../migrations"))
	if _, err := pool.Exec(t.Context(), "CREATE DATABASE agent_e2e"); err != nil {
		t.Fatal(err)
	}
	systemURL, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	systemURL.Path = "/agent_e2e"
	systemDSN := systemURL.String()

	agent := startAgentFixture(t, systemDSN)
	agentPool, err := database.Connect(t.Context(), systemDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer agentPool.Close()
	_, err = agentPool.Exec(t.Context(), `
		CREATE FUNCTION reject_test_enqueue() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			RAISE EXCEPTION 'fixture enqueue failure';
		END;
		$$;
		CREATE TRIGGER reject_test_enqueue BEFORE INSERT ON dbos.workflow_status
			FOR EACH ROW EXECUTE FUNCTION reject_test_enqueue();
	`)
	if err != nil {
		t.Fatal(err)
	}

	s3 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/artifacts" || r.URL.Query().Get("list-type") != "2" {
			t.Errorf("unexpected S3 request: %s %s", r.Method, r.URL)
			http.Error(w, "unexpected S3 request", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/xml")
		_, _ = io.WriteString(w, `<ListBucketResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/"><IsTruncated>false</IsTruncated></ListBucketResult>`)
	}))
	t.Cleanup(s3.Close)
	server := startBackend(t, binary, dsn, systemDSN, s3.URL)
	client := &http.Client{Timeout: 15 * time.Second, Transport: &http.Transport{}}
	t.Cleanup(client.CloseIdleConnections)
	query := "  " + strings.Repeat("☀", 64) + "  "
	assertAPIError(t, client, server.baseURL, http.MethodPost, "/conversations", startJSON(firstID, query),
		http.StatusServiceUnavailable, "Service unavailable")
	if _, err := agentPool.Exec(t.Context(), "DROP TRIGGER reject_test_enqueue ON dbos.workflow_status"); err != nil {
		t.Fatal(err)
	}

	var start, repeated, next, other models.StartResponse
	const collection = "/conversations"
	path := collection + "/" + firstID
	request(t, client, server.baseURL, http.MethodPost, collection, startJSON(firstID, query), http.StatusAccepted, &start)
	request(t, client, server.baseURL, http.MethodPost, collection, startJSON(firstID, query), http.StatusAccepted, &repeated)
	if start.ID != firstID || start.ConversationID != firstID || start.RunNumber != repeated.RunNumber ||
		start.Title != strings.Repeat("☀", 60) || start.RunNumber < 1 ||
		!start.Active || start.CancelRequested || !repeated.Active || repeated.CancelRequested {
		t.Fatalf("unexpected enqueue responses: %+v %+v", start, repeated)
	}
	assertAPIError(t, client, server.baseURL, http.MethodPost, collection, startJSON(firstID, "other query"),
		http.StatusConflict, "Conversation or run state conflict")
	assertAPIError(t, client, server.baseURL, http.MethodPost, path+"/runs", startJSON(secondID, "too soon"),
		http.StatusConflict, "Conversation or run state conflict")
	assertAPIError(t, client, server.baseURL, http.MethodDelete, path, "", http.StatusConflict, "Conversation or run state conflict")
	assertAPIError(t, client, server.baseURL, http.MethodPost, collection, `{"query":" "}`, http.StatusBadRequest, "Invalid request")
	request(t, client, server.baseURL, http.MethodPost, collection, startJSON(otherID, "parallel"), http.StatusAccepted, &other)

	firstEvents := path + "/runs/" + firstID + "/events"
	disconnectStream(t, client, server.baseURL+firstEvents)
	var detail models.ConversationDetail
	request(t, client, server.baseURL, http.MethodGet, path, "", http.StatusOK, &detail)
	if detail.ActiveRun == nil || detail.ActiveRun.Query != query || len(detail.Turns) != 0 {
		t.Fatalf("unexpected active detail: %+v", detail)
	}

	if err := server.stop(); err != nil {
		t.Fatal(err)
	}
	release(t, agent, firstID)
	server = startBackend(t, binary, dsn, systemDSN, s3.URL)
	detail = waitForTurns(t, client, server.baseURL, path, 1)
	var publicData map[string]json.RawMessage
	if err := json.Unmarshal(detail.Turns[0].Data, &publicData); err != nil {
		t.Fatal(err)
	}
	if detail.Turns[0].ID != firstID || publicData["output"] != nil || publicData["usage"] == nil {
		t.Fatalf("unexpected public turn: %s", detail.Turns[0].Data)
	}
	var storedOutput []byte
	if err := pool.QueryRow(t.Context(), "SELECT data->'output' FROM turns WHERE id = $1", firstID).Scan(&storedOutput); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(storedOutput), "chart_ref") {
		t.Fatalf("stored turn lost original output: %s", storedOutput)
	}
	replay := readStream(t, client, server.baseURL+firstEvents, "1")
	_, terminal, found := strings.Cut(replay, "event: done\ndata: ")
	if strings.Contains(replay, "id: 1\n") || !strings.Contains(replay, "id: 2\nevent: answer") ||
		!found {
		t.Fatalf("unexpected resumed SSE: %q", replay)
	}
	var donePayload map[string]json.RawMessage
	if err := json.Unmarshal([]byte(terminal), &donePayload); err != nil {
		t.Fatal(err)
	}
	if len(donePayload) != 3 || string(donePayload["usage"]) != `{"total_tokens":3}` ||
		string(donePayload["rounds"]) != "1" || string(donePayload["duration_sec"]) != "0.1" {
		t.Fatalf("unexpected done payload: %s", terminal)
	}

	var renamed models.Conversation
	request(t, client, server.baseURL, http.MethodPatch, path, `{"title":"  New title  "}`, http.StatusOK, &renamed)
	if renamed.Title != "New title" || !renamed.UpdatedAt.After(detail.UpdatedAt) {
		t.Fatalf("unexpected renamed response: %+v", renamed)
	}
	request(t, client, server.baseURL, http.MethodGet, collection, "", http.StatusOK, new([]models.Conversation))

	request(t, client, server.baseURL, http.MethodPost, path+"/runs", startJSON(secondID, "second"), http.StatusAccepted, &next)
	if next.RunNumber <= start.RunNumber {
		t.Fatalf("run numbers did not increase: %+v %+v", start, next)
	}
	assertHistory(t, agent, secondID, query)

	// Let DBOS complete while saving to the application DB is temporarily blocked.
	_, err = pool.Exec(t.Context(), `
		CREATE FUNCTION reject_test_save() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			RAISE EXCEPTION 'fixture persistence failure';
		END;
		$$;
		CREATE TRIGGER reject_test_save BEFORE INSERT ON turns
			FOR EACH ROW EXECUTE FUNCTION reject_test_save();
	`)
	if err != nil {
		t.Fatal(err)
	}
	release(t, agent, secondID)
	resultCtx, stopWaiting := context.WithTimeout(t.Context(), 5*time.Second)
	defer stopWaiting()
	handle, err := dbos.RetrieveWorkflow[json.RawMessage](dbos.From(agent, resultCtx), secondID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := handle.GetResult(); err != nil {
		t.Fatalf("DBOS success before cancellation: %v", err)
	}

	cancelPath := path + "/runs/" + secondID + "/cancel"
	for range 2 {
		var ack map[string]string
		request(t, client, server.baseURL, http.MethodPost, cancelPath, "", http.StatusAccepted, &ack)
		if len(ack) != 1 || ack["run_id"] != secondID {
			t.Fatalf("unexpected cancellation acknowledgement: %+v", ack)
		}
	}
	assertAPIError(t, client, server.baseURL, http.MethodPost, path+"/runs/"+firstID+"/cancel", "",
		http.StatusConflict, "Conversation or run state conflict")

	if _, err := pool.Exec(t.Context(), "DROP TRIGGER reject_test_save ON turns"); err != nil {
		t.Fatal(err)
	}
	second := readStream(t, client, server.baseURL+path+"/runs/"+secondID+"/events", "")
	if !strings.Contains(second, "event: done") || strings.Contains(second, "event: cancelled") {
		t.Fatalf("late cancellation changed a completed result: %q", second)
	}
	request(t, client, server.baseURL, http.MethodPost, path+"/runs", startJSON(secondID, "second"), http.StatusAccepted, &repeated)
	if repeated.Active || repeated.CancelRequested || repeated.RunNumber != next.RunNumber {
		t.Fatalf("unexpected finalized start response: %+v", repeated)
	}

	otherPath := collection + "/" + otherID
	request(t, client, server.baseURL, http.MethodPost, otherPath+"/runs/"+otherID+"/cancel", "", http.StatusAccepted, new(map[string]string))
	var polling struct {
		ActiveRun *models.Run `json:"active_run"`
	}
	request(t, client, server.baseURL, http.MethodGet, otherPath+"/active-run", "", http.StatusOK, &polling)
	if polling.ActiveRun == nil || !polling.ActiveRun.CancelRequested {
		t.Fatalf("expected active run awaiting cancellation: %+v", polling.ActiveRun)
	}
	release(t, agent, otherID)
	cancelled := readStream(t, client, server.baseURL+otherPath+"/runs/"+otherID+"/events", "")
	if !strings.Contains(cancelled, "event: cancelled") || strings.Contains(cancelled, "event: done") {
		t.Fatalf("unexpected cooperatively cancelled SSE: %q", cancelled)
	}
	waitForTurns(t, client, server.baseURL, otherPath, 0)

	request(t, client, server.baseURL, http.MethodPost, path+"/runs", startJSON(failureID, "fail"), http.StatusAccepted, &next)
	failure := readStream(t, client, server.baseURL+path+"/runs/"+failureID+"/events", "")
	if !strings.Contains(failure, "event: run_failed") || strings.Contains(failure, "event: failed") {
		t.Fatalf("unexpected failed SSE: %q", failure)
	}
	waitForTurns(t, client, server.baseURL, path, 2)
	request(t, client, server.baseURL, http.MethodDelete, path, "", http.StatusNoContent, nil)
	assertAPIError(t, client, server.baseURL, http.MethodGet, path, "", http.StatusNotFound, "Not found")
}

func startJSON(id, query string) string {
	body, err := json.Marshal(models.StartRequest{RequestID: id, Query: query})
	if err != nil {
		panic(err)
	}
	return string(body)
}

func startAgentFixture(t *testing.T, dsn string) dbos.Context {
	t.Helper()
	ctx, err := dbos.NewContext(t.Context(), dbos.Config{AppName: "local-agent", DatabaseURL: dsn})
	if err != nil {
		t.Fatal(err)
	}
	dbos.RegisterWorkflow(ctx, fixtureWorkflow, dbos.WithWorkflowName("agent_workflow"))
	dbos.ListenQueues(ctx, "agent-queue")
	if err := dbos.Launch(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := dbos.Shutdown(ctx, 5*time.Second); err != nil {
			t.Errorf("stop DBOS fixture: %v", err)
		}
	})
	if _, err := dbos.RegisterQueue(ctx, "agent-queue", dbos.WithGlobalConcurrency(8),
		dbos.WithQueueBasePollingInterval(100*time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	return ctx
}

func fixtureWorkflow(ctx dbos.Context, input dbos.PortableWorkflowArgs) (map[string]any, error) {
	data := map[string]any{
		"kind": "done", "rounds": 1, "duration_sec": 0.1, "usage": map[string]int{"total_tokens": 3},
		"output": []map[string]any{{"role": "user", "content": input.PositionalArgs[0]},
			{"role": "assistant", "chart_ref": "chart-r1"}},
	}
	if input.PositionalArgs[0] == "fail" {
		return nil, errors.New("fixture failure before any events")
	}
	if err := dbos.WriteStream(ctx, "agent_events", map[string]any{"kind": "round_started", "round": 1, "attempt_id": "a"}); err != nil {
		return nil, err
	}
	if _, err := dbos.Recv[string](ctx, "release", 30*time.Second); err != nil {
		return nil, err
	}
	if input.PositionalArgs[0] == "parallel" {
		id, err := dbos.GetWorkflowID(ctx)
		if err != nil {
			return nil, err
		}
		rows, err := dbos.ListWorkflows(ctx, dbos.WithFilterWorkflowIDs(id))
		if err != nil {
			return nil, err
		}
		if len(rows) == 1 && rows[0].Attributes["lifecycle"] == "cancel_requested" {
			return map[string]any{"kind": "cancelled"}, nil
		}
	}
	event := map[string]any{"kind": "answer", "text": "☀", "round": 1, "attempt_id": "a"}
	return data, dbos.WriteStream(ctx, "agent_events", event)
}

func release(t *testing.T, agent dbos.Context, workflowID string) {
	t.Helper()
	if err := dbos.Send(agent, workflowID, "go", "release", dbos.WithPortableSend()); err != nil {
		t.Fatal(err)
	}
}

func assertHistory(t *testing.T, agent dbos.Context, runID, query string) {
	t.Helper()
	rows, err := dbos.ListWorkflows(agent, dbos.WithFilterWorkflowIDs(runID), dbos.WithFilterLoadInput(true))
	if err != nil || len(rows) != 1 {
		t.Fatalf("lookup workflow: %v %v", err, rows)
	}
	input := rows[0].Input.(map[string]any)["positionalArgs"].([]any)
	history := input[1].([]any)
	if len(input) != 4 || len(history) != 2 || history[0].(map[string]any)["content"] != query {
		t.Fatalf("wrong workflow arguments: %+v", input)
	}
}

func waitForTurns(t *testing.T, client *http.Client, baseURL, path string, count int) models.ConversationDetail {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		var detail models.ConversationDetail
		request(t, client, baseURL, http.MethodGet, path, "", http.StatusOK, &detail)
		if len(detail.Turns) == count && detail.ActiveRun == nil {
			return detail
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("expected %d finalized turns", count)
	return models.ConversationDetail{}
}

func disconnectStream(t *testing.T, client *http.Client, endpoint string) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	resp, err := client.Do(req)
	cancel()
	if err != nil {
		t.Fatal(err)
	}
	if err := resp.Body.Close(); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("open stream: %d", resp.StatusCode)
	}
}

func readStream(t *testing.T, client *http.Client, endpoint, lastID string) string {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, endpoint, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Last-Event-ID", lastID)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			t.Error(err)
		}
	}()
	data, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("read stream: HTTP %d: %v: %s", resp.StatusCode, err, data)
	}
	return string(data)
}

func request(
	t *testing.T, client *http.Client, baseURL, method, path, body string, status int, target any,
) {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), method, baseURL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	response, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer func() {
		if err := response.Body.Close(); err != nil {
			t.Errorf("close response body for %s %s: %v", method, path, err)
		}
	}()

	data, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read %s %s: %v", method, path, err)
	}
	if response.StatusCode != status {
		t.Fatalf("%s %s: HTTP %d, want %d, body = %s", method, path, response.StatusCode, status, data)
	}
	if target == nil {
		if len(data) != 0 {
			t.Fatalf("%s %s: expected empty body, got %s", method, path, data)
		}
		return
	}
	if got := response.Header.Get("Content-Type"); got != "application/json" {
		t.Fatalf("%s %s: Content-Type = %q, want application/json", method, path, got)
	}
	if err := json.Unmarshal(data, target); err != nil {
		t.Fatalf("decode %s %s: %v, body = %s", method, path, err, data)
	}
}

func assertAPIError(
	t *testing.T, client *http.Client, baseURL, method, path, body string, status int, message string,
) {
	t.Helper()

	var result map[string]string
	request(t, client, baseURL, method, path, body, status, &result)
	if result["error"] != message {
		t.Fatalf("%s %s: error = %q, want %q", method, path, result["error"], message)
	}
}

type backendProcess struct {
	baseURL string
	logFile string
	cancel  context.CancelFunc
	done    chan struct{}
	waitErr error
}

func startBackend(t *testing.T, binary, dsn, systemDSN, s3Endpoint string) *backendProcess {
	t.Helper()

	root := t.TempDir()
	workDir := filepath.Join(root, "src", "backend")
	if err := os.MkdirAll(workDir, 0o700); err != nil {
		t.Fatal(err)
	}
	logFile, err := os.Create(filepath.Join(root, "backend.log"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := logFile.Close(); err != nil {
			t.Errorf("close backend log file: %v", err)
		}
	}()

	ctx, cancel := context.WithCancel(t.Context())
	cmd := exec.CommandContext(ctx, binary)
	cmd.Dir = workDir
	cmd.Env = []string{
		"HOST=127.0.0.1", "PORT=0", "DATABASE_URL=" + dsn, "DBOS_SYSTEM_DATABASE_URL=" + systemDSN, "WRITE_TIMEOUT=1s",
		"S3_ENDPOINT_URL=" + s3Endpoint, "S3_BUCKET=artifacts", "AWS_ACCESS_KEY_ID=fixture-key", "AWS_SECRET_ACCESS_KEY=fixture-secret",
	}
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = 5 * time.Second
	if err := cmd.Start(); err != nil {
		cancel()
		t.Fatalf("start backend: %v", err)
	}

	server := &backendProcess{logFile: logFile.Name(), cancel: cancel, done: make(chan struct{})}
	go func() {
		server.waitErr = cmd.Wait()
		close(server.done)
	}()
	t.Cleanup(func() {
		if err := server.stop(); err != nil {
			t.Errorf("stop backend: %v\n%s", err, server.logs())
		}
	})

	server.baseURL = waitForBackendAddress(t, server)
	return server
}

func waitForBackendAddress(t *testing.T, server *backendProcess) string {
	t.Helper()

	timeout := time.NewTimer(10 * time.Second)
	defer timeout.Stop()
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()

	for {
		data, err := os.ReadFile(server.logFile)
		if err != nil {
			t.Fatalf("read backend logs: %v", err)
		}
		for line := range bytes.SplitSeq(data, []byte("\n")) {
			var entry struct {
				Message string `json:"msg"`
				Address string `json:"address"`
			}
			if json.Unmarshal(line, &entry) == nil && entry.Message == "Server starting" && entry.Address != "" {
				return "http://" + entry.Address
			}
		}

		select {
		case <-server.done:
			t.Fatalf("backend exited during startup: %v\n%s", server.waitErr, server.logs())
		case <-timeout.C:
			t.Fatalf("backend startup timed out\n%s", server.logs())
		case <-ticker.C:
		}
	}
}

func (server *backendProcess) stop() error {
	server.cancel()
	<-server.done
	if errors.Is(server.waitErr, context.Canceled) {
		return nil
	}
	return server.waitErr
}

func (server *backendProcess) logs() string {
	data, _ := os.ReadFile(server.logFile)
	return string(data)
}
