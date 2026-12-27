# 0091. Prepare reusable observations before rendering

Accepted for v1. Narrows the scope of “metric computation” in
[ADR 0021](0021-visualization-canonical-data-model.md) and follows
[ADR 0024](0024-mark-encoding-view-spec.md) and
[ADR 0076](0076-metrics-monitoring-on-adopted-specs.md).

## Decision

Prepare values that a reader could cite, export, use in an alert or reuse in
another chart before running Track. Keep reusable source converters and
preparation workflows in Track Lab. The owner of a dataset supplies any
project-specific definitions and can run a local script. The handoff to
Track remains versioned JSONL with one record kind per file.

Keep computations that only affect the current drawing in Track. A chart may
select and order rows, arrange series on axes, stack bars or show a trailing
mean over the selected records. These choices leave the saved observations
unchanged. Keep the current View Spec vocabulary.

## Why

A count needs a definition of identity and coverage. A join needs a key,
cardinality and often a rule about what was known on a given date. A weekly
series needs a reporting calendar and a choice of sum, last observation or
another measure. A chart renderer cannot infer those decisions from axis
labels. Calculating them separately in each chart would also let a chart
disagree with a table or alert using the same inputs.

The [reading example](../../examples/reading/README.md) already separates book
records from genre totals. The [research example](../../examples/research-observations/README.md)
keeps availability and units alongside the observations. The
[daily bulletin example](../../examples/prepare-chart-data/README.md) shows a
producer grouping feed events and joining a coverage calendar before Track
draws a moving average.

## Consequences

Save the rule and input versions needed to reproduce a derived series.
Rebuild the data when the rule, source or reporting period changes. A
display-only change such as a different axis title can reuse the same file.
If another consumer needs the displayed average, give that series its own
definition and compute it in the producer. See the
[preparation rules](../spec/visualization.md#preparing-observations) for details.
