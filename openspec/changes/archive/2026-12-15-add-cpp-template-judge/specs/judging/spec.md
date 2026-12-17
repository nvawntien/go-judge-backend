## MODIFIED Requirements

### Requirement: J07 Standard mode and supported languages

For absent or standard mode the worker SHALL judge a submission in Standard mode, running the supplied complete program with each official input on standard input. It SHALL support the exact language identifiers CPP, GO, PYTHON, and JAVA. C++ SHALL compile with C++17 and level-three optimization; Go and Java SHALL compile before execution, while Python SHALL run through Python 3 without a separate compilation step. Blank or unsupported language identifiers, empty source, and an empty testcase list SHALL be non-retryable failures.

#### Scenario: Compiled or interpreted submission

- **WHEN** the language is CPP, GO, or JAVA
- **THEN** the worker compiles the program once before executing testcases

#### Scenario: Python submission

- **WHEN** the language is PYTHON
- **THEN** the worker executes the source directly through Python 3 for each testcase

#### Scenario: Unsupported spelling or empty source

- **WHEN** the language identifier is lowercase go or the source is empty
- **THEN** the worker treats execution preparation as a non-retryable failure

### Requirement: J08 Compilation budget and outcome

Compilation SHALL request CPU time of at least 30 seconds or the official CPU limit, whichever is larger, memory of at least 512 MiB or the official memory limit, whichever is larger, wall time twice its CPU limit, and a process limit of 500. Any returned non-success compilation status SHALL produce COMPILATION_ERROR with no testcase results. For a template, compiler output SHALL contain only a generic component error with no driver text. For standard programs, compilation output SHALL prefer standard error, then standard output, then the executor error, with known internal path prefixes removed and surrounding whitespace trimmed. A successful compilation SHALL require a reusable executable artifact.

#### Scenario: Small official limits

- **WHEN** official limits are two seconds CPU time and 256 MiB memory
- **THEN** compilation requests 30 seconds CPU time, 60 seconds wall time, 512 MiB memory, and a process limit of 500

#### Scenario: Non-success compilation status

- **WHEN** the Sandbox returns a compilation failure or an internal-error status for compilation
- **THEN** the worker produces COMPILATION_ERROR and does not run testcases

#### Scenario: Missing compiled artifact

- **WHEN** compilation reports success but provides no executable artifact identity
- **THEN** the worker returns a retryable processing failure

## ADDED Requirements

### Requirement: C++ queue component execution

Judge SHALL use only canonical Problem mode to compose a CPP component with its fixed queue driver, preserve attempts and execution budgets, and reject unknown modes, unsupported languages and forbidden includes. Driver details SHALL stay private.

#### Scenario: Judge an eligible queue implementation

- **WHEN** a queue submission is admitted in CPP with valid component code
- **THEN** the existing sandbox executes it against the official queue operations and publishes the attempt-correlated verdict

#### Scenario: Compilation failure

- **WHEN** the composed program fails compilation
- **THEN** the learner gets a compilation error without driver code or hidden data
