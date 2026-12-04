import html
import logging
import os
import re
from contextlib import asynccontextmanager

import psycopg
from dotenv import load_dotenv
from fastapi import FastAPI, HTTPException
from pgvector.psycopg import register_vector
from psycopg_pool import ConnectionPool
from pydantic import BaseModel, Field
from sentence_transformers import SentenceTransformer

load_dotenv()
logger = logging.getLogger("blog-search")
logging.basicConfig(level=logging.INFO)

# -----------------------------------
# Config
# -----------------------------------

DATABASE_URL = os.getenv("DATABASE_URL", "postgresql://admin:secret@localhost:5432/mydb")

# 512-token model, much better retrieval quality than all-MiniLM-L6-v2 (256 tokens).
# Other good options (set QUERY_PREFIX accordingly):
#   BAAI/bge-m3                  -> 8192 tokens, multilingual (Hindi/Punjabi too), 1024 dims, heavier
#   BAAI/bge-large-en-v1.5       -> best English quality, 1024 dims, slower
MODEL_NAME = os.getenv("EMBED_MODEL", "BAAI/bge-base-en-v1.5")
# bge models want this prefix on *queries only* (not on documents). Use "" for bge-m3.
QUERY_PREFIX = os.getenv("QUERY_PREFIX", "Represent this sentence for searching relevant passages: ")

CHUNK_TOKENS = int(os.getenv("CHUNK_TOKENS", "350"))      # stays below the model's 512 limit
OVERLAP_TOKENS = int(os.getenv("OVERLAP_TOKENS", "50"))
MAX_PIECE_WORDS = 120                                       # hard split for very long sentences
CHUNKS_PER_RESULT = 5                                       # candidate chunks fetched per wanted result

model: SentenceTransformer | None = None
pool: ConnectionPool | None = None


# -----------------------------------
# Application startup / shutdown
# -----------------------------------

@asynccontextmanager
async def lifespan(app: FastAPI):
    global model, pool

    logger.info("Loading embedding model %s ...", MODEL_NAME)
    model = SentenceTransformer(MODEL_NAME)
    dim = model.get_embedding_dimension()

    # Create the extension/table/index first, on a plain autocommit connection,
    # so the pool can register the vector type on every connection afterwards.
    with psycopg.connect(DATABASE_URL, autocommit=True) as conn:
        conn.execute("CREATE EXTENSION IF NOT EXISTS vector")
        conn.execute(f"""
            CREATE TABLE IF NOT EXISTS blog_chunks (
                id          BIGSERIAL PRIMARY KEY,
                blog_id     BIGINT NOT NULL REFERENCES articles(id) ON DELETE CASCADE,
                chunk_index INT    NOT NULL,
                chunk_text  TEXT   NOT NULL,
                embedding   VECTOR({dim}) NOT NULL,
                created_at  TIMESTAMPTZ DEFAULT now(),
                UNIQUE (blog_id, chunk_index)
            )
        """)
        # Without an index every search is a full table scan.
        conn.execute("""
            CREATE INDEX IF NOT EXISTS blog_chunks_embedding_idx
            ON blog_chunks USING hnsw (embedding vector_cosine_ops)
        """)

    pool = ConnectionPool(
        DATABASE_URL, min_size=1, max_size=10,
        configure=register_vector, open=False,
    )
    pool.open()
    pool.wait()
    logger.info("Model loaded (%d dims), database ready.", dim)

    yield

    pool.close()
    logger.info("Shut down.")


app = FastAPI(title="Blog Semantic Search API", lifespan=lifespan)


# -----------------------------------
# Text preparation + chunking
# -----------------------------------

def clean_text(text: str | None) -> str:
    if not text:
        return ""
    text = re.sub(r"<(script|style).*?</\1>", " ", text, flags=re.S | re.I)
    text = re.sub(r"<[^>]+>", " ", text)          # strip HTML tags
    return html.unescape(text)


def split_pieces(text: str) -> list[str]:
    pieces = []
    for part in re.split(r"(?<=[.!?])\s+|\n{2,}", text):
        words = part.split()
        for i in range(0, len(words), MAX_PIECE_WORDS):
            pieces.append(" ".join(words[i:i + MAX_PIECE_WORDS]))
    return pieces


def chunk_text(text: str) -> list[str]:
    """Split text into overlapping chunks that fit the model's token window."""
    pieces = split_pieces(text)
    if not pieces:
        return []

    lengths = [len(ids) for ids in model.tokenizer(pieces, add_special_tokens=False)["input_ids"]]

    chunks, cur, cur_len = [], [], 0
    for piece, n in zip(pieces, lengths):
        if cur and cur_len + n > CHUNK_TOKENS:
            chunks.append(" ".join(p for p, _ in cur))
            overlap, o_len = [], 0                 # carry the tail over for context
            for p, l in reversed(cur):
                if o_len + l > OVERLAP_TOKENS:
                    break
                overlap.insert(0, (p, l))
                o_len += l
            cur, cur_len = overlap, o_len
        cur.append((piece, n))
        cur_len += n
    if cur:
        chunks.append(" ".join(p for p, _ in cur))
    return chunks


def embed_texts(texts: list[str]):
    return model.encode(texts, batch_size=32, normalize_embeddings=True)


# -----------------------------------
# Indexing logic
# -----------------------------------

def index_article(blog_id: int, description, content) -> int:
    """Chunk + embed one article and replace its stored chunks. Returns chunk count."""
    body = clean_text(f"{description or ''}\n\n{content or ''}")
    chunks = chunk_text(body)
    if not chunks:
        return 0

    # Prepending a short description gives every chunk the article's topic.
    context = (description or "").strip()[:200]
    docs = [f"{context}\n\n{c}" if context else c for c in chunks]
    embeddings = embed_texts(docs)                 # done outside any DB transaction

    rows = [(blog_id, i, chunks[i], embeddings[i]) for i in range(len(chunks))]
    with pool.connection() as conn:                # commits on success, rolls back on error
        with conn.cursor() as cur:
            cur.execute("DELETE FROM blog_chunks WHERE blog_id = %s", (blog_id,))
            cur.executemany(
                "INSERT INTO blog_chunks (blog_id, chunk_index, chunk_text, embedding) "
                "VALUES (%s, %s, %s, %s)",
                rows,
            )
    return len(chunks)


# -----------------------------------
# Request models
# -----------------------------------

class EmbedRequest(BaseModel):
    blogId: int


class SearchRequest(BaseModel):
    query: str = Field(min_length=1, max_length=1000)
    limit: int = Field(default=5, ge=1, le=50)


# -----------------------------------
# Health check
# -----------------------------------

@app.get("/")
def home():
    return {"status": "running", "model": MODEL_NAME, "model_loaded": model is not None}


# -----------------------------------
# API 1: Embed a blog
# -----------------------------------

@app.post("/blogs/embed")
def embed_blog(request: EmbedRequest):
    try:
        with pool.connection() as conn:
            article = conn.execute(
                "SELECT id, description, content FROM articles WHERE id = %s",
                (request.blogId,),
            ).fetchone()
        # connection is back in the pool before the slow embedding step

        if article is None:
            raise HTTPException(status_code=404, detail="Blog not found")

        n_chunks = index_article(*article)
        if n_chunks == 0:
            raise HTTPException(status_code=422, detail="Blog has no text to embed")

        return {
            "success": True,
            "blogId": request.blogId,
            "chunks": n_chunks,
            "message": "Blog embeddings stored successfully",
        }

    except HTTPException:
        raise
    except Exception:
        logger.exception("embed_blog failed")
        raise HTTPException(status_code=500, detail="Internal server error")


# -----------------------------------
# API 1b: Backfill blogs that have no embeddings yet
# -----------------------------------

@app.post("/blogs/embed-missing")
def embed_missing(limit: int = 50):
    try:
        with pool.connection() as conn:
            articles = conn.execute(
                """
                SELECT a.id, a.description, a.content
                FROM articles a
                WHERE NOT EXISTS (SELECT 1 FROM blog_chunks c WHERE c.blog_id = a.id)
                LIMIT %s
                """,
                (min(max(limit, 1), 500),),
            ).fetchall()

        done = sum(1 for a in articles if index_article(*a) > 0)
        return {"success": True, "processed": done}

    except Exception:
        logger.exception("embed_missing failed")
        raise HTTPException(status_code=500, detail="Internal server error")


# -----------------------------------
# API 2: Semantic search
# -----------------------------------

@app.post("/blogs/search")
def search_blogs(request: SearchRequest):
    try:
        query_vec = embed_texts([QUERY_PREFIX + request.query.strip()])[0]
        candidates = request.limit * CHUNKS_PER_RESULT

        with pool.connection() as conn:
            # HNSW returns at most ef_search rows (default 40), so raise it
            # to cover the number of candidate chunks we ask for.
            conn.execute(f"SET LOCAL hnsw.ef_search = {min(max(candidates, 40), 1000)}")

            rows = conn.execute(
                """
                WITH nearest AS (
                    SELECT blog_id, chunk_text, embedding <=> %(q)s AS distance
                    FROM blog_chunks
                    ORDER BY embedding <=> %(q)s
                    LIMIT %(n)s
                )
                SELECT DISTINCT ON (a.id)
                       a.id, a.description, n.chunk_text, n.distance
                FROM nearest n
                JOIN articles a ON a.id = n.blog_id
                ORDER BY a.id, n.distance
                """,
                {"q": query_vec, "n": candidates},
            ).fetchall()

        # best matching chunk per blog -> rank blogs by it
        rows.sort(key=lambda r: r[3])
        rows = rows[: request.limit]

        return {
            "success": True,
            "query": request.query,
            "total": len(rows),
            "results": [
                {
                    "blogId": r[0],
                    "description": r[1],
                    "matchedSnippet": r[2],
                    "distance": float(r[3]),
                    "score": round(1 - float(r[3]), 4),
                }
                for r in rows
            ],
        }

    except Exception:
        logger.exception("search_blogs failed")
        raise HTTPException(status_code=500, detail="Internal server error")