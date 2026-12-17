-- +goose Up
-- Retained Quiz visibility statement. Attempt storage is separately reserved.
ALTER TABLE public.quizzes ADD COLUMN is_hidden boolean NOT NULL DEFAULT false;
