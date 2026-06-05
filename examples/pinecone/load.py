import json
import os

from pinecone import Pinecone


pc = Pinecone(api_key=os.environ["PINECONE_API_KEY"])
index = pc.Index(os.environ["PINECONE_INDEX"])

records = []
with open("chunks.jsonl", encoding="utf-8") as f:
    for line in f:
        chunk = json.loads(line)
        records.append({"_id": chunk["id"], "text": chunk["text"], **chunk["metadata"]})

index.upsert_records(os.environ.get("PINECONE_NAMESPACE", "default"), records)
