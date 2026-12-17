# Task 1.1 review correction — T1-01

Independent review accepted the frozen foundation, locks, compatibility models and provisional budgets at `6f678886fac635e7f27557f03134ac986992357c`. GitHub readback confirms that exact checkpoint completed with 19 successful checks and three intentional skips. PR #84 remained draft.

T1-01 identified a correlated row whose Line was `missing _msg field`, with duplicated environment/service stream entries. The initial serialized-response check and browser query check did not validate displayed row content. Original query, screenshot and resource evidence remain preserved alongside the corrected artifacts under docs/evidence/m0-14-task-1-1/.

The ingestion URL now maps application message to VictoriaLogs `_msg`, while bounded environment/service stream fields come only from parsed application JSON. The fixture asserts a real returned frame and row, exact Line `Synthetic fixture verdict`, all four diagnostic identifiers/event fields, and exactly two normalized stream fields. Anonymous POST to the actual datasource query returns 401. The authenticated Explore browser visibly displays the expected message. The locked stack fixture passes all eight checks with the same versions, plugin and budgets.

T1-01 is resolved and Task 1.1 completion is retained under the owner's explicit correction acceptance. Task 2.1 is authorized next after this passing checkpoint, with later integration and operational gates preserved.
