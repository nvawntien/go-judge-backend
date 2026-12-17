\getenv runtime_password AI_VECTOR_DB_PASSWORD
CREATE ROLE ai LOGIN PASSWORD :'runtime_password';
