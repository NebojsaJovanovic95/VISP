import os
from dataclasses import dataclass


@dataclass(frozen=True)
class Config:
    rabbitmq_url: str
    s3_endpoint: str
    s3_region: str
    s3_bucket: str
    s3_access_key: str
    s3_secret_key: str
    model_reference: str


def load_config() -> Config:
    required = {
        "VISP_RABBITMQ_URL": os.getenv("VISP_RABBITMQ_URL"),
        "S3_ENDPOINT": os.getenv("S3_ENDPOINT"),
        "S3_REGION": os.getenv("S3_REGION"),
        "S3_BUCKET": os.getenv("S3_BUCKET"),
        "S3_ACCESS_KEY": os.getenv("S3_ACCESS_KEY"),
        "S3_SECRET_KEY": os.getenv("S3_SECRET_KEY"),
        "MODEL_REFERENCE": os.getenv("MODEL_REFERENCE"),
    }

    missing = [name for name, value in required.items() if not value]
    if missing:
        raise ValueError(
            f"Required environment variables are missing: {', '.join(missing)}"
        )

    return Config(
        rabbitmq_url=required["VISP_RABBITMQ_URL"],
        s3_endpoint=required["S3_ENDPOINT"],
        s3_region=required["S3_REGION"],
        s3_bucket=required["S3_BUCKET"],
        s3_access_key=required["S3_ACCESS_KEY"],
        s3_secret_key=required["S3_SECRET_KEY"],
        model_reference=required["MODEL_REFERENCE"],
    )
