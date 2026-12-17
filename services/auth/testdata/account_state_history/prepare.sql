-- Synthetic retained accounts exist BEFORE observed enrollment. No backdating facts.
INSERT INTO public.users (id,username,email,password,role,is_active,is_suspended,created_at,updated_at)
VALUES
('99999999-9999-4999-8999-999999999991','history-baseline','history-baseline@example.invalid','synthetic-hash','admin',true,false,'2020-01-01 00:00:00+00','2020-01-01 00:00:00+00'),
('99999999-9999-4999-8999-999999999992','history-ties','history-ties@example.invalid','synthetic-hash','moderator',true,false,'2020-01-01 00:00:00+00','2020-01-01 00:00:00+00');
-- Preserve the existing disposable Auth runner's retained-Membership down guard.
INSERT INTO public.membership_audit
(id,request_id,actor_id,user_id,action,previous_premium_until,premium_until,created_at)
VALUES ('99999999-9999-4999-8999-999999999993','99999999-9999-4999-8999-999999999994',
'99999999-9999-4999-8999-999999999991','99999999-9999-4999-8999-999999999991',
'grant',NULL,clock_timestamp()+interval '1 day',clock_timestamp());
