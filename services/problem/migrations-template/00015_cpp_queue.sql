-- +goose Up
ALTER TABLE public.problems
  ADD COLUMN judge_mode text NOT NULL DEFAULT '',
  ADD COLUMN starter_code text NOT NULL DEFAULT '',
  ADD COLUMN forbid_includes boolean NOT NULL DEFAULT false,
  ADD CONSTRAINT problem_component_shape CHECK (
    (judge_mode = '' AND starter_code = '' AND NOT forbid_includes)
    OR (judge_mode = 'cpp-queue-v1' AND octet_length(starter_code) BETWEEN 1 AND 16384 AND btrim(starter_code) <> '')
  );

-- +goose StatementBegin
CREATE FUNCTION public.keep_judging_contract() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
  IF (NEW.judge_mode, NEW.starter_code, NEW.forbid_includes)
     IS DISTINCT FROM (OLD.judge_mode, OLD.starter_code, OLD.forbid_includes) THEN
    RAISE EXCEPTION 'Problem judging contract is immutable';
  END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER preserve_judging_contract BEFORE UPDATE ON public.problems
FOR EACH ROW EXECUTE FUNCTION public.keep_judging_contract();
