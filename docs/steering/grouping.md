# Issue grouping

Grouping decides whether a new event joins an existing **Issue** or opens a new one. Algorithm and
intent follow bugsink; it is deterministic and runs in the **digest** stage.

## Algorithm

1. **Extract type & value** from the event:
   - If `exception.values` is present, use the **last** exception in the chain (the most specific /
     outermost crash). `type = exception.type` (default `"Error"`, trimmed to 128 chars),
     `value = exception.value` (trimmed to ~1024 chars).
   - If `mechanism.synthetic` is true, the `type` is not meaningful → use the **crash function name**
     (from the last in-app frame) instead, with empty value.
   - If there is no exception, fall back to the log message (`logentry.formatted`/`message`).
2. **Determine transaction/culprit**: `transaction` field, else `"<no transaction>"`.
3. **Compose the default grouping key**:
   ```
   default = title(type, value) + " ⋄ " + transaction
   ```
   where `title` normalizes the type+value into a stable, human-readable string.
4. **Apply fingerprint override** if the event carries `fingerprint` (array). Join its parts with
   `" ⋄ "`, substituting the literal token `{{ default }}` with the composed default key:
   ```
   fingerprint = ["my-group", "{{ default }}"]
   → "my-group ⋄ " + default
   ```
5. **Hash**: `grouping_key_hash = sha256(grouping_key)`.
6. **Lookup/create**: find `groupings` by `(project_id, grouping_key_hash)`.
   - Hit → use its `issue_id`.
   - Miss → create a new `Issue` (allocate next `short_id`) + `Grouping` row, emit a `first_seen`
     `TurningPoint`, and fire the `new_issue` alert rule.

## Normalization rules (stability matters)

- Trim type/value to fixed lengths to avoid unbounded keys.
- Strip volatile substrings from values where safe (memory addresses `0x…`, UUIDs, line/col numbers
  embedded in messages) so the same logical error groups together. Keep this conservative — prefer
  over-splitting to wrong-merging.
- The grouping key is computed from the **resolved** payload (after source-map resolution) so
  de-minified JS errors group by original symbol names, not minified ones.

## Regression detection

For an event landing on an **already-resolved** issue:
- If the event's `release` is newer than the release the issue was resolved in (or the issue was
  resolved with no release qualifier), mark it **regressed**: set status back to `unresolved`, emit a
  `regressed` `TurningPoint`, and fire the `regression` alert rule.
- "Resolved in next release" issues regress when an event arrives in any release after the resolving
  one.

## Merging & manual fingerprints (later phase)

- Users can **merge** issues (point multiple groupings at one issue) and **split** is not supported
  (would require re-digest).
- Project-level **fingerprint rules** (match by type/message/path → custom fingerprint) can override
  step 4 before hashing.

## Testing

`internal/issues/grouping_test.go` is table-driven over fixture events in `testdata/`: same logical
error → same hash; distinct errors → distinct hashes; fingerprint with/without `{{ default }}`;
synthetic mechanism path; log-message fallback; regression across releases.
