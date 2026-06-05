import json
import os

from qdrant_client import QdrantClient
from qdrant_client.models import PointStruct


def embed(text: str):
    raise NotImplementedError("Connect this example to your embedding model.")


client = QdrantClient(url=os.environ.get("QDRANT_URL", "http://localhost:6333"))
collection = os.environ.get("QDRANT_COLLECTION", "docs")

points = []
with open("chunks.jsonl", encoding="utf-8") as f:
    for line in f:
        chunk = json.loads(line)
        vector = embed(chunk["text"])  # Replace with your embedding model.
        points.append(PointStruct(id=chunk["id"], vector=vector, payload=chunk["metadata"] | {"text": chunk["text"]}))

client.upsert(collection_name=collection, points=points)
