-- +goose Up
-- One row per question a sign-in asked the owner: which messages of the owner are answers of a sign-in rather than
-- conversation, also after a restart, when the channel delivers an unconfirmed answer again.
CREATE TABLE sign_in_questions (
    id          bigserial PRIMARY KEY,
    asked_at    timestamptz NOT NULL DEFAULT now(),
    answered_at timestamptz
);
