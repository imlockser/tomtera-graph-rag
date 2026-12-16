from itertools import batched

from openai import OpenAI

from ..settings import ingest_settings


class Embedder:
    def __init__(self) -> None:
        self._client: OpenAI | None = None
        self._model: str = ""

    def setup(
        self,
        base_url: str = ingest_settings.litellm_base_url,
        api_key: str = ingest_settings.litellm_api_key.get_secret_value(),
        model: str = ingest_settings.embedding_model,
    ) -> None:
        self._client = OpenAI(base_url=base_url, api_key=api_key)
        self._model = model

    def close(self) -> None:
        if self._client is not None:
            self._client.close()
            self._client = None
            self._model = ""

    @property
    def client(self) -> OpenAI:
        if self._client is None:
            raise RuntimeError("Embedder is not initialized. Call setup() first.")
        return self._client

    @property
    def model(self) -> str:
        if not self._model:
            raise RuntimeError("Embedder is not initialized. Call setup() first.")
        return self._model

    def embed(
        self,
        input: list[str] | str,
        batch_size: int = ingest_settings.embedding_batch_size,
    ) -> list[list[float]]:
        if isinstance(input, str):
            input = [input]

        embeddings: list[list[float]] = []

        for batch in batched(input, batch_size):
            response = self.client.embeddings.create(
                model=self.model,
                input=list(batch),
                # LiteLLM/Ollama returns float vectors without this SDK option.
                extra_body={"encoding_format": None},
            )
            items = sorted(response.data, key=lambda item: item.index)
            if [item.index for item in items] != list(range(len(batch))):
                raise ValueError(
                    "Embedding response indices do not match the input batch."
                )
            embeddings.extend(item.embedding for item in items)

        return embeddings


embedder = Embedder()
