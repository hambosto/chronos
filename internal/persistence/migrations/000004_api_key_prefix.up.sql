-- M1.4 api_keys standard shape (DECISIONS section 91): the prefix
-- column is the key's public handle (`chr_<public-id>`) — the
-- lookup key and log-safe identifier. Keys are always minted in the
-- `chr_<public-id>.<secret>` shape; only the SHA-256 hash of the
-- whole key is stored as the verifier.

ALTER TABLE api_keys
  ADD CONSTRAINT api_keys_prefix_not_empty CHECK (prefix <> ''),
  ADD CONSTRAINT api_keys_key_hash_not_empty CHECK (key_hash <> '');

CREATE UNIQUE INDEX api_keys_prefix_unique ON api_keys (prefix);
CREATE UNIQUE INDEX api_keys_key_hash_unique ON api_keys (key_hash);
