from unittest.mock import Mock, patch

from inference_engine.config import S3Config
from inference_engine.s3_storage import S3Storage


def test_initializes_s3_client() -> None:
    config = S3Config(
        s3_endpoint="http://localhost:8333",
        s3_region="us-east-1",
        s3_access_key="admin",
        s3_secret_key="password",
        s3_bucket="visp",
    )

    with patch("inference_engine.s3_storage.boto3.client") as client_factory:
        S3Storage(config)

    client_factory.assert_called_once_with(
        "s3",
        endpoint_url="http://localhost:8333",
        region_name="us-east-1",
        aws_access_key_id="admin",
        aws_secret_access_key="password",
    )


def test_get_image_returns_image_bytes() -> None:
    config = S3Config(
        s3_endpoint="http://localhost:8333",
        s3_region="us-east-1",
        s3_access_key="admin",
        s3_secret_key="password",
        s3_bucket="visp",
    )

    image_bytes = b"image-data"
    body = Mock()
    body.read.return_value = image_bytes

    client = Mock()
    client.get_object.return_value = {"Body": body}

    with patch(
        "inference_engine.s3_storage.boto3.client",
        return_value=client,
    ):
        storage = S3Storage(config)
        result = storage.get_image("frames/image-123.png")

    client.get_object.assert_called_once_with(
        Bucket="visp",
        Key="frames/image-123.png",
    )
    body.read.assert_called_once_with()
    assert result == image_bytes
