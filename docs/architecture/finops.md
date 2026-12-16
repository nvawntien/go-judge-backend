# FinOps and unit economics

[ADR-0004](adr/0004-azure-topology-and-subscription-layout.md) assigns separate student credits to S1 production, S2 staging, S3 temporary tests, S4 shared storage and S5 cold recovery. The original approximately USD 100 per subscription cannot be pooled. Platform operators track each subscription's spend, expiry and forecast separately. This model uses historical dollars and the owner's submission exception remains in effect. It sets no new approval or power schedule.

## Reproducible estimate

Use the revised November 28 Korea Central planning table in [M0-13 evidence](../evidence/m0-13-phase-a.md). Its earlier NAT alternative is historical. For a retained S2-sized environment over 30 days, with billable VM hours A and J, estimate USD **29.30 + 0.208 A + 0.052 J** before usage charges.

| Driver | 30-day basis | USD |
|---|---|---:|
| Three retained 64 GiB E6 disks | 3 × 4.80 | 14.40 |
| Two static addresses | 2 × 720 × 0.005 | 7.20 |
| Key Vault private endpoint and DNS zone | 720 × 0.01 assumed + 0.50 | 7.70 |
| App and Judge compute | 720 hours each at the rates above | 187.20 |

A continuously allocated pair totals **216.50**, about 7.22/day. At four hours/day each the total is **60.50**, about 2.02/day. With both deallocated throughout, 29.30 remains. Guest shutdown alone is insufficient for this saving. S1 can use the continuous case as a sensitivity estimate until its actual sizing and bill are known. S3 would incur retained days and billed hours when activated. S4 Hot LRS at the recorded first-tier 0.02/GB-month adds 1.00 for an assumed 50 GB. Include retained versions, operations, transfer, DNS queries, vault usage and monitoring growth when reconciling invoices. S5 assumes no running pair.

## Unit costs and growth

For an illustrative production month, use the continuous pair alone, 300 daily active learners each making three practice submissions/day and four assumed one-hour contests at the [capacity profile](workload-capacity.md). Each contest generates 600 × 5 + 3,000 × 2 = 9,000 official submissions. Total volume is 63,000 including practice.

- Fully allocated cost per 1,000 submissions is 216.50 × 1,000 / 63,000 = **USD 3.44**.
- One contest hour receives **USD 0.30** at uniform time allocation (216.50 / 720). Extra workers would add their billed hours. This excludes preparation and recovery time.
- Monthly cost per average daily active learner is **USD 0.72** (216.50 / 300). Unique monthly active users require a separate measured denominator. AI answer cost is deferred with F-19.

These are alternative allocations of the same subtotal. At **5×** volume (315,000 submissions, 1,500 daily users), unchanged resources still cost 216.50 before usage, with no assurance of acceptable latency. A linear replication proxy of five equivalent environments costs **USD 1,082.50/month** before shared and variable costs. The three largest drivers are App compute (748.80), Judge compute (187.20) and retained disks (72.00). This proxy prices resource growth without prescribing five clusters. Actual queue demand may require disproportionate Judge capacity. Five times the illustrative S4 volume adds 5.00 separately.

## Monitoring and limits

For [NFR-F01–F05](../product/nfr.md) compare weekly Cost Management actuals and projected burn with remaining credit and expiry. Check 50/80/100% alerts and delivery independently. M0-13 recorded an S2 USD 80 budget and approximately 3.34 current spend at inspection. Neither establishes today's balance or notification delivery. Continuous operation exceeds the original single credit at these rates. [ADR-0017](adr/0017-s2-on-demand-and-application-gitops.md) supersedes NFR-F03's S2 scheduling premise. Keep cost visibility under the submission exception.
