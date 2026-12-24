-- +goose Up
DELETE FROM channel_accounts WHERE channel = 'voice';
