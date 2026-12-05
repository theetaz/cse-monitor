-- 026: persona agents (roadmap 4.5, matrix I8). Each assistant answer records the persona
-- that wrote it (value, dividend, technical, macro, risk; '' for the general assistant), so a
-- thread can mix personas and the label survives a reload. Idempotent: runs on every start.
ALTER TABLE ai_chat_messages ADD COLUMN IF NOT EXISTS persona TEXT NOT NULL DEFAULT '';
