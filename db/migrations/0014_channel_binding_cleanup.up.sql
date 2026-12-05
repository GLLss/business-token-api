-- Priority and weight describe a model's supply on a channel, not the channel connection itself.
ALTER TABLE channels
    DROP COLUMN IF EXISTS priority,
    DROP COLUMN IF EXISTS weight;
