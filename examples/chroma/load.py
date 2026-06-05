import json

import chromadb


client = chromadb.PersistentClient(path="./chroma")
collection = client.get_or_create_collection("docs")

with open("chunks.jsonl", encoding="utf-8") as f:
    for line in f:
        chunk = json.loads(line)
        collection.add(ids=[chunk["id"]], documents=[chunk["text"]], metadatas=[chunk["metadata"]])
