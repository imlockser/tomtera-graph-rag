from pathlib import Path
from uuid import UUID

import boto3
from boto3.s3.transfer import TransferConfig
from botocore.config import Config

from ..settings import S3Settings, ingest_settings


class S3Writer:
    def __init__(self) -> None:
        settings = S3Settings.model_validate({})
        self._bucket = settings.s3_bucket
        self._client = boto3.client(
            "s3",
            endpoint_url=settings.s3_endpoint_url,
            region_name=settings.aws_region,
            aws_access_key_id=settings.aws_access_key_id,
            aws_secret_access_key=settings.aws_secret_access_key.get_secret_value(),
            config=Config(
                max_pool_connections=ingest_settings.download_concurrency,
                s3={"addressing_style": "path"},
            ),
        )

    def close(self) -> None:
        self._client.close()

    def upload(self, path: Path, document_id: UUID) -> None:
        self._client.upload_file(
            str(path),
            self._bucket,
            f"documents/{document_id}.pdf",
            ExtraArgs={"ContentType": "application/pdf"},
            Config=TransferConfig(use_threads=False),
        )
