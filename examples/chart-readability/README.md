# Check a weekly chart before sharing it

The [crowded](crowded.viewspec.json) and [revised](revised.viewspec.json)
specs both read the same [synthetic weekly totals](issues.jsonl). Run the
following commands from the root of a Track checkout with `track` on `PATH`.

```sh
example=examples/chart-readability
track render --spec "$example/crowded.viewspec.json" --lint --renderer svg
track render --spec "$example/revised.viewspec.json" --lint --renderer svg
```

The first command reports five warnings at 480 × 320 pixels.

- Both teams have low contrast. `#eee` and `#EEEEEE` are the same gray,
  so they also trigger one duplicate-color warning. The revision uses
  distinct dark blue and red.
- Four long week labels compete for 102 pixels each. The revision uses
  the shorter `time` field for the same weeks.
- The highest count is 11. The bars use 5.5% of the fixed 0–200 scale.
  The revision allows automatic scaling. If other charts need the same
  scale, keeping a fixed range can be useful.

The second command returns an empty `warnings` array. Both commands exit 0
and leave the files untouched. To compare the actual SVGs, run the following
commands and open the paths in the JSON output.

```sh
example=examples/chart-readability
out=$(mktemp -d)
track render --spec "$example/crowded.viewspec.json" --renderer svg --out "$out/crowded.svg"
track render --spec "$example/revised.viewspec.json" --renderer svg --out "$out/revised.svg"
```

Omit `--renderer svg` when checking an HTML chart. HTML can hide dense
ticks or scroll a long legend. See the [check scope](../../docs/spec/visualization.md#readability-checks)
for the color and layout assumptions behind each warning.
