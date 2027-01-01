from typing import TYPE_CHECKING, cast

if TYPE_CHECKING:
    from mypy_boto3_s3 import S3Client

import boto3  # pyright: ignore[reportMissingTypeStubs]
from mypy_boto3_s3 import S3Client

from inference_engine.config import S3Config


class S3Storage:
    def __init__(self, config: S3Config) -> None:
        self._client: S3Client = cast(
            S3Client,
            boto3.client(  # pyright: ignore[reportUnknownMemberType]
                "s3",
                endpoint_url=config.s3_endpoint,
                region_name=config.s3_region,
                aws_access_key_id=config.s3_access_key,
                aws_secret_access_key=config.s3_secret_key,
            ),
        )
        self._bucket = config.s3_bucket

    def get_image(self, image_reference: str) -> bytes:
        response = self._client.get_object(
            Bucket=self._bucket,
            Key=image_reference,
        )
        return cast(bytes, response["Body"].read())  # pyright: ignore[reportUnknownMemberType]
