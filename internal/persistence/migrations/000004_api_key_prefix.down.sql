DROP INDEX api_keys_prefix_unique;
DROP INDEX api_keys_key_hash_unique;
ALTER TABLE api_keys
  DROP CONSTRAINT api_keys_key_hash_not_empty,
  DROP CONSTRAINT api_keys_prefix_not_empty;
