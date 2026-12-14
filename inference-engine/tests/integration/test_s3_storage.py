from io import BytesIO
from pathlib import Path

from PIL import Image

from inference_engine.config import load_s3_config
from inference_engine.s3_storage import S3Storage


def test_get_image_from_seaweed() -> None:
    project_root = Path(__file__).resolve().parents[3]
    image_path = project_root / "data" / "frames" / "test-image.png"

    expected_bytes = image_path.read_bytes()

    storage = S3Storage(config=load_s3_config())
    actual_bytes = storage.get_image(image_reference="test-image.png")

    assert actual_bytes == expected_bytes

    with Image.open(BytesIO(actual_bytes)) as image:
        image.verify()
