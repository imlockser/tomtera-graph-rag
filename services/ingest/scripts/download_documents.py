import argparse
import fcntl
import hashlib
import json
import logging
import os
import re
from collections.abc import Iterator
from concurrent.futures import ThreadPoolExecutor
from contextlib import contextmanager
from itertools import islice, zip_longest
from pathlib import Path
from threading import Lock
from time import monotonic, sleep
from urllib.parse import parse_qs, urlsplit
from xml.etree import ElementTree

import httpx
from pypdf import PdfReader
from pypdf.errors import PyPdfError

DIRECTORY = Path(__file__).resolve().parents[1] / "data" / "documents"
ESEARCH = "https://eutils.ncbi.nlm.nih.gov/entrez/eutils/esearch.fcgi"
BUCKET = "pmc-oa-opendata"
CLOUD = f"https://{BUCKET}.s3.amazonaws.com"
LICENSES = {
    "CC0",
    "CC BY",
    "CC BY-SA",
    "CC BY-NC",
    "CC BY-NC-SA",
    "CC BY-ND",
    "CC BY-NC-ND",
}
FILTERS = "open_access[filter] AND has_pdf[filter] NOT pmc embargo[filter]"
TOPICS = (
    '"history of medicine"[Title/Abstract] OR "medical history"[Title]',
    '"ancient Egyptian medicine"[Title/Abstract] OR "ancient Greek medicine"[Title/Abstract] OR "Roman medicine"[Title/Abstract]',
    "Hippocrates[Title] OR Hippocratic[Title]",
    '"Renaissance medicine"[Title/Abstract] OR Vesalius[Title/Abstract] OR "history of anatomy"[Title/Abstract]',
    '"Edward Jenner"[Title/Abstract] OR ("smallpox vaccination"[Title/Abstract] AND histor*[Title/Abstract])',
    'variolation[Title] OR "Mary Wortley Montagu"[Title/Abstract] OR "Benjamin Jesty"[Title/Abstract] OR (variolation[Title/Abstract] AND histor*[Title])',
    '"Louis Pasteur"[Title/Abstract] OR "history of microbiology"[Title/Abstract] OR (rabies[Title] AND vaccination[Title] AND histor*[Title/Abstract])',
    '"Alexander Fleming"[Title/Abstract] OR (penicillin[Title] AND histor*[Title/Abstract])',
    '"Howard Florey"[Title/Abstract] OR "Ernst Chain"[Title/Abstract]',
    'Röntgen[Title] OR Roentgen[Title] OR "history of radiology"[Title/Abstract] OR (Röntgen[Title/Abstract] AND histor*[Title])',
    '"history of surgery"[Title/Abstract] OR "history of immunology"[Title/Abstract] OR "history of diagnosis"[Title/Abstract] OR "history of diagnostic medicine"[Title/Abstract]',
)
logger = logging.getLogger(__name__)


class RateLimit:
    def __init__(self, interval: float) -> None:
        self.interval = interval
        self.next_request = 0.0
        self.lock = Lock()

    def wait(self) -> None:
        with self.lock:
            sleep(max(0, self.next_request - monotonic()))
            self.next_request = monotonic() + self.interval


class PMC:
    def __init__(self, client: httpx.Client) -> None:
        self.client = client
        self.eutils = RateLimit(0.35)
        self.cloud = RateLimit(0.1)

    @contextmanager
    def request(
        self, url: str, params: dict[str, str] | None = None
    ) -> Iterator[httpx.Response]:
        rate = self.eutils if url == ESEARCH else self.cloud
        for attempt in range(3):
            rate.wait()
            retry_after = ""
            opened = False
            try:
                with self.client.stream("GET", url, params=params) as response:
                    if attempt < 2 and response.status_code in {
                        429,
                        500,
                        502,
                        503,
                        504,
                    }:
                        retry_after = response.headers.get("Retry-After", "")
                    else:
                        response.raise_for_status()
                        opened = True
                        yield response
                        return
            except httpx.TransportError:
                if opened or attempt == 2:
                    raise
            sleep(int(retry_after) if retry_after.isdecimal() else 2**attempt)
        raise RuntimeError(f"Unable to read {url}")

    def candidates(self, limit: int) -> Iterator[str]:
        queries = []
        for topic in TOPICS:
            params = {
                "db": "pmc",
                "retmode": "json",
                "sort": "relevance",
                "retmax": str(min(10_000, max(24, limit * 2))),
                "tool": "tomtera",
                "term": f"({topic}) AND {FILTERS}",
            }
            if email := os.environ.get("NCBI_EMAIL"):
                params["email"] = email
            with self.request(ESEARCH, params) as response:
                response.read()
                result = response.json()["esearchresult"]
                queries.append(result["idlist"])
        seen = set()
        for row in zip_longest(*queries):
            for identifier in row:
                if (
                    identifier is not None
                    and identifier.isascii()
                    and identifier.isdecimal()
                ):
                    pmcid = f"PMC{identifier}"
                    if pmcid not in seen:
                        seen.add(pmcid)
                        yield pmcid

    def metadata(self, pmcid: str) -> Iterator[dict]:
        with self.request(
            CLOUD, {"list-type": "2", "prefix": f"metadata/{pmcid}."}
        ) as response:
            listing = ElementTree.fromstring(response.read())
        keys = [
            key.text
            for key in listing.findall("./{*}Contents/{*}Key")
            if key.text and re.fullmatch(rf"metadata/{pmcid}\.\d+\.json", key.text)
        ]
        for key in sorted(keys, key=lambda key: int(key.split(".")[1]), reverse=True):
            with self.request(f"{CLOUD}/{key}") as response:
                response.read()
                metadata = response.json()
            if metadata.get("is_retracted") is True:
                return
            if (
                metadata.get("is_pmc_openaccess") is True
                and metadata.get("is_retracted") is False
                and metadata.get("license_code") in LICENSES
                and metadata.get("title")
                and metadata.get("pdf_url")
            ):
                yield metadata

    def download(self, directory: Path, pmcid: str) -> tuple[dict, bool] | None:
        try:
            for metadata in self.metadata(pmcid):
                version = metadata["version"]
                pdf = urlsplit(metadata["pdf_url"])
                if (
                    pdf.scheme != "s3"
                    or pdf.netloc != BUCKET
                    or pdf.path != f"/{pmcid}.{version}/{pmcid}.{version}.pdf"
                ):
                    logger.warning("%s has an unexpected PDF URL", pmcid)
                    continue
                checksum = parse_qs(pdf.query).get("md5", [""])[0]
                url = CLOUD + pdf.path
                if not re.fullmatch(r"[a-f0-9]{32}", checksum):
                    continue
                path = directory / f"{pmcid}.pdf"
                if path.exists() and digest(path, "md5") != checksum:
                    path = directory / f"{pmcid}.{checksum}.pdf"
                existed = path.exists()
                if not self.save_pdf(url, path, checksum):
                    continue
                return {
                    "pmcid": pmcid,
                    "version": version,
                    "doi": (metadata.get("doi") or "").strip().lower(),
                    "title": metadata["title"],
                    "license": metadata["license_code"],
                    "url": url,
                    "filename": path.name,
                    "sha256": digest(path, "sha256"),
                }, not existed
        except httpx.HTTPStatusError as exc:
            if exc.response.status_code != 404:
                raise
            logger.warning("%s is unavailable", pmcid)
        return None

    def save_pdf(self, url: str, path: Path, checksum: str) -> bool:
        if path.is_file() and digest(path, "md5") == checksum and valid_pdf(path):
            return True
        temporary = path.with_suffix(".pdf.part")
        try:
            with self.request(url) as response, temporary.open("wb") as target:
                for block in response.iter_bytes():
                    target.write(block)
            if digest(temporary, "md5") != checksum or not valid_pdf(temporary):
                logger.warning(
                    "Rejected PDF with missing text, invalid structure, or checksum mismatch: %s",
                    path.name,
                )
                return False
            temporary.replace(path)
            return True
        finally:
            temporary.unlink(missing_ok=True)


def digest(path: Path, algorithm: str) -> str:
    with path.open("rb") as source:
        return hashlib.file_digest(source, algorithm).hexdigest()


def valid_pdf(path: Path) -> bool:
    try:
        with path.open("rb") as source:
            if source.read(5) != b"%PDF-":
                return False
            source.seek(0)
            reader = PdfReader(source)
            if reader.is_encrypted:
                return False
            # shortcut: sample the first five pages, extend the scan for a corpus with long front matter.
            return any(
                sum(character.isalpha() for character in page.extract_text()) >= 100
                for page in islice(reader.pages, 5)
            )
    except PyPdfError, ValueError, KeyError, TypeError, RecursionError:
        return False


def write_manifest(path: Path, documents: list[dict]) -> None:
    temporary = path.with_suffix(".json.part")
    temporary.write_text(
        json.dumps({"documents": documents}, ensure_ascii=False, indent=2) + "\n",
        encoding="utf-8",
    )
    temporary.replace(path)


def download_documents(directory: Path, limit: int, concurrency: int) -> int:
    manifest = directory / "manifest.json"
    documents: list[dict] = []
    hashes, dois, ids = set(), set(), set()
    existing = (
        json.loads(manifest.read_text(encoding="utf-8"))["documents"]
        if manifest.is_file()
        else None
    )
    if existing is not None:
        for entry in existing:
            pmcid = entry["pmcid"]
            if not re.fullmatch(r"PMC\d+", pmcid) or not re.fullmatch(
                rf"{pmcid}(\.[a-f0-9]{{32}})?\.pdf", entry["filename"]
            ):
                raise ValueError(f"Invalid PMC entry in {manifest}")
            path = directory / entry["filename"]
            if (
                path.is_file()
                and entry["license"] in LICENSES
                and digest(path, "sha256") == entry["sha256"]
                and entry["sha256"] not in hashes
                and pmcid not in ids
                and (not entry["doi"] or entry["doi"] not in dois)
            ):
                documents.append(entry)
                hashes.add(entry["sha256"])
                dois.add(entry["doi"])
                ids.add(pmcid)
    if documents != existing:
        write_manifest(manifest, documents)
    if len(documents) >= limit:
        return len(documents)

    with (
        httpx.Client(
            timeout=45, headers={"User-Agent": "Tomtera/0.1 (PMC corpus downloader)"}
        ) as client,
        ThreadPoolExecutor(max_workers=concurrency) as executor,
    ):
        pmc = PMC(client)
        candidates = (pmcid for pmcid in pmc.candidates(limit) if pmcid not in ids)
        while len(documents) < limit:
            batch = list(islice(candidates, min(concurrency, limit - len(documents))))
            if not batch:
                break
            for result in executor.map(
                lambda pmcid: pmc.download(directory, pmcid), batch
            ):
                if result is None:
                    continue
                entry, created = result
                if entry["sha256"] in hashes or (entry["doi"] and entry["doi"] in dois):
                    if created:
                        (directory / entry["filename"]).unlink()
                    continue
                documents.append(entry)
                hashes.add(entry["sha256"])
                dois.add(entry["doi"])
                ids.add(entry["pmcid"])
                write_manifest(manifest, documents)
                logger.info(
                    "%s: %s (%s)", entry["pmcid"], entry["title"], entry["license"]
                )
    return len(documents)


def main() -> None:
    parser = argparse.ArgumentParser(
        description="Download licensed historical PDFs from PMC."
    )
    parser.add_argument("--directory", type=Path, default=DIRECTORY)
    parser.add_argument("--limit", type=int, default=80)
    parser.add_argument(
        "--concurrency", type=int, default=os.environ.get("DOWNLOAD_CONCURRENCY", "8")
    )
    args = parser.parse_args()
    if args.limit < 1 or args.concurrency < 1:
        parser.error("--limit and --concurrency must be positive")

    logging.basicConfig(level=logging.INFO, format="%(message)s")
    logging.getLogger("httpx").setLevel(logging.WARNING)
    logging.getLogger("pypdf").setLevel(logging.ERROR)
    args.directory.mkdir(parents=True, exist_ok=True)
    with (args.directory / ".download.lock").open("a") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX)
        count = download_documents(args.directory, args.limit, args.concurrency)
    logger.info("Available PDFs in %s: %d", args.directory, count)
    if count < args.limit:
        raise SystemExit(f"Found {count} eligible PDFs of {args.limit} requested.")


if __name__ == "__main__":
    main()
