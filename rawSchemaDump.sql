--
-- PostgreSQL database dump
--

\restrict 8iBa4vE6EW1QnSd5ncaGKbVj54SsF2gbq3tHNox3dcqUojy0OTSYB1ZWqaHl1Wu

-- Dumped from database version 17.12 (Debian 17.12-1.pgdg12+1)
-- Dumped by pg_dump version 17.12 (Debian 17.12-1.pgdg12+1)

SET statement_timeout = 0;
SET lock_timeout = 0;
SET idle_in_transaction_session_timeout = 0;
SET transaction_timeout = 0;
SET client_encoding = 'UTF8';
SET standard_conforming_strings = on;
SELECT pg_catalog.set_config('search_path', '', false);
SET check_function_bodies = false;
SET xmloption = content;
SET client_min_messages = warning;
SET row_security = off;

--
-- Name: vector; Type: EXTENSION; Schema: -; Owner: -
--

CREATE EXTENSION IF NOT EXISTS vector WITH SCHEMA public;


--
-- Name: EXTENSION vector; Type: COMMENT; Schema: -; Owner: -
--

COMMENT ON EXTENSION vector IS 'vector data type and ivfflat and hnsw access methods';


SET default_tablespace = '';

SET default_table_access_method = heap;

--
-- Name: article_images; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.article_images (
    id bigint NOT NULL,
    article_id bigint NOT NULL,
    filename text NOT NULL,
    mime_type character varying(100) NOT NULL,
    image_data bytea NOT NULL,
    created_at timestamp with time zone DEFAULT now()
);


--
-- Name: article_images_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.article_images_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: article_images_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.article_images_id_seq OWNED BY public.article_images.id;


--
-- Name: article_upvotes; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.article_upvotes (
    id bigint NOT NULL,
    user_id bigint NOT NULL,
    article_id bigint NOT NULL,
    created_at timestamp with time zone DEFAULT now()
);


--
-- Name: article_upvotes_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.article_upvotes_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: article_upvotes_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.article_upvotes_id_seq OWNED BY public.article_upvotes.id;


--
-- Name: articles; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.articles (
    id bigint NOT NULL,
    user_id bigint,
    title character varying(500) NOT NULL,
    description text,
    content text NOT NULL,
    images text[] DEFAULT '{}'::text[],
    image_types text[] DEFAULT '{}'::text[],
    created_at timestamp with time zone DEFAULT now(),
    updated_at timestamp with time zone DEFAULT now(),
    image_data bytea[] DEFAULT '{}'::bytea[],
    upvotes bigint DEFAULT 0 NOT NULL,
    CONSTRAINT valid_image_arrays CHECK ((cardinality(images) = cardinality(image_types)))
);


--
-- Name: articles_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.articles_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: articles_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.articles_id_seq OWNED BY public.articles.id;


--
-- Name: blog_chunks; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.blog_chunks (
    id bigint NOT NULL,
    blog_id bigint NOT NULL,
    chunk_index integer NOT NULL,
    chunk_text text NOT NULL,
    embedding public.vector(768) NOT NULL,
    created_at timestamp with time zone DEFAULT now()
);


--
-- Name: blog_chunks_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.blog_chunks_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: blog_chunks_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.blog_chunks_id_seq OWNED BY public.blog_chunks.id;


--
-- Name: users; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.users (
    id bigint NOT NULL,
    username character varying(100) NOT NULL,
    email character varying(255),
    password text,
    created_at timestamp with time zone DEFAULT now(),
    name character varying(100) NOT NULL,
    password_hash text NOT NULL
);


--
-- Name: users_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.users_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: users_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.users_id_seq OWNED BY public.users.id;


--
-- Name: article_images id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.article_images ALTER COLUMN id SET DEFAULT nextval('public.article_images_id_seq'::regclass);


--
-- Name: article_upvotes id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.article_upvotes ALTER COLUMN id SET DEFAULT nextval('public.article_upvotes_id_seq'::regclass);


--
-- Name: articles id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.articles ALTER COLUMN id SET DEFAULT nextval('public.articles_id_seq'::regclass);


--
-- Name: blog_chunks id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.blog_chunks ALTER COLUMN id SET DEFAULT nextval('public.blog_chunks_id_seq'::regclass);


--
-- Name: users id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.users ALTER COLUMN id SET DEFAULT nextval('public.users_id_seq'::regclass);


--
-- Name: article_images article_images_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.article_images
    ADD CONSTRAINT article_images_pkey PRIMARY KEY (id);


--
-- Name: article_upvotes article_upvotes_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.article_upvotes
    ADD CONSTRAINT article_upvotes_pkey PRIMARY KEY (id);


--
-- Name: article_upvotes article_upvotes_user_id_article_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.article_upvotes
    ADD CONSTRAINT article_upvotes_user_id_article_id_key UNIQUE (user_id, article_id);


--
-- Name: articles articles_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.articles
    ADD CONSTRAINT articles_pkey PRIMARY KEY (id);


--
-- Name: blog_chunks blog_chunks_blog_id_chunk_index_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.blog_chunks
    ADD CONSTRAINT blog_chunks_blog_id_chunk_index_key UNIQUE (blog_id, chunk_index);


--
-- Name: blog_chunks blog_chunks_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.blog_chunks
    ADD CONSTRAINT blog_chunks_pkey PRIMARY KEY (id);


--
-- Name: users users_email_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.users
    ADD CONSTRAINT users_email_key UNIQUE (email);


--
-- Name: users users_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.users
    ADD CONSTRAINT users_pkey PRIMARY KEY (id);


--
-- Name: users users_username_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.users
    ADD CONSTRAINT users_username_key UNIQUE (username);


--
-- Name: article_images_article_id_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX article_images_article_id_idx ON public.article_images USING btree (article_id);


--
-- Name: article_upvotes_article_id_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX article_upvotes_article_id_idx ON public.article_upvotes USING btree (article_id);


--
-- Name: article_upvotes_user_id_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX article_upvotes_user_id_idx ON public.article_upvotes USING btree (user_id);


--
-- Name: articles_user_id_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX articles_user_id_idx ON public.articles USING btree (user_id);


--
-- Name: blog_chunks_blog_id_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX blog_chunks_blog_id_idx ON public.blog_chunks USING btree (blog_id);


--
-- Name: blog_chunks_embedding_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX blog_chunks_embedding_idx ON public.blog_chunks USING hnsw (embedding public.vector_cosine_ops);


--
-- Name: article_images article_images_article_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.article_images
    ADD CONSTRAINT article_images_article_id_fkey FOREIGN KEY (article_id) REFERENCES public.articles(id) ON DELETE CASCADE;


--
-- Name: article_upvotes article_upvotes_article_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.article_upvotes
    ADD CONSTRAINT article_upvotes_article_id_fkey FOREIGN KEY (article_id) REFERENCES public.articles(id) ON DELETE CASCADE;


--
-- Name: article_upvotes article_upvotes_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.article_upvotes
    ADD CONSTRAINT article_upvotes_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: articles articles_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.articles
    ADD CONSTRAINT articles_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE SET NULL;


--
-- Name: blog_chunks blog_chunks_blog_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.blog_chunks
    ADD CONSTRAINT blog_chunks_blog_id_fkey FOREIGN KEY (blog_id) REFERENCES public.articles(id) ON DELETE CASCADE;


--
-- PostgreSQL database dump complete
--

\unrestrict 8iBa4vE6EW1QnSd5ncaGKbVj54SsF2gbq3tHNox3dcqUojy0OTSYB1ZWqaHl1Wu

