# VISP Punch List

This document tracks deferred work, outstanding considerations, and improvements that are intentionally excluded from the current implementation scope.

## Punch Item 1 - Frame Submission Validation and Sender Trust

**Status:** Deferred

**Description:** Revisit validation and trust of incoming frame submissions.

**Considerations:**
- Determine whether the Server should verify that submitted camera IDs belong to registered cameras.
- Define how the Server establishes that frame submissions originate from a trusted Camera Acquisition instance.
- Evaluate authentication and authorization requirements for distributed deployments.

**Current Decision:**

Camera Acquisition retrieves registered camera configurations from the Server and submits frames using the camera IDs provided by the Server.

The frame submission handler does not perform an additional database existence check. Additional validation and sender authentication are deferred until platform security requirements are addressed.

**Revisit:** During security hardening and distributed deployment planning.

## Punch item 2 — Systems Completion-Aligned Verification and Documentation

**Status:** Deferred

**Description:**

Establish a structured verification, testing, and completion documentation framework for VISP, drawing on systems completion and commissioning methodologies used in industrial projects.

The framework should define how software testing, physical installation checks, integration testing, subsystem testing, and system completion are documented and managed throughout the project lifecycle.

**Future considerations:**
- Define documentation requirements for physical installation and mechanical checks, including Inspection and Test Records (ITRs).
- Establish conventions for recording unit and integration test results.
- Define subsystem and system test procedures, acceptance criteria, and test records.
- Establish traceability between requirements, tests, completion criteria, and recorded results.
- Define how deficiencies, outstanding work, and completion status are tracked.
- Establish commissioning and operational handover documentation.

**Current decision:**
- This framework is outside the scope of the initial VISP release.
- Existing Go automated tests and project documentation remain sufficient for current development.
- Live integration and subsystem testing can be documented directly within the relevant implementation milestones.
- Revisit this item when planning the platform's deployment, commissioning, and operational handover requirements.

**What we do now:**

Document significant integration and functional verification activities within the relevant milestone. Do not introduce a formal completion documentation framework for the initial release.

This is deferred work, not a blocker for the initial release.

## Punch Item 3 - Inference Task Scheduling Index

**Status:** Deferred

**Description:**

Review and optimize the database index supporting retrieval of the latest inference task for a CameraSubscription.

**Considerations:**

The index `idx_tasks_camera_subscription_created_at` was initially created with the following partial condition:

```sql
WHERE submitted_at IS NOT NULL
```

However, scheduling retrieves the latest inference task regardless of its lifecycle status, including pending tasks.

Consequently, this partial index cannot fully support the latest-task lookup.

**Current Decision:**

- Scheduling queries correctly include tasks regardless of status.
- The existing non-partial index on `camera_subscription_id` still supports the lookup.
- The partial composite index is not required for correctness.
- A non-partial composite index on `(camera_subscription_id, created_at DESC)` may provide better query performance.

**Revisit:** During database performance review or before production deployment, using query-plan analysis to determine the appropriate index.

## Punch Item 4 — Comprehensive Inference Failure Handling and Distributed Recovery

**Status:** Deferred

**Description:**

Revisit and expand inference task failure handling and recovery beyond the requirements of the initial VISP release.

This may include more comprehensive handling of distributed failures, messaging reliability, uncertain message delivery, and recovery across multiple Server and Inference Engine instances.

**Future considerations:**
- Evaluate advanced recovery mechanisms for uncertain RabbitMQ publication outcomes.
- Consider transactional outbox or equivalent approaches for database and message consistency.
- Evaluate recovery behaviour across multiple VISP Server and Inference Engine instances.
- Consider more advanced retry strategies and failure classification.
- Review additional monitoring and operational tooling for failed or stalled inference tasks.

**Current Decision:**

- M6G will implement only the minimum practical failure-handling and recovery behaviour required for the initial VISP release and existing system requirements.
- A simple, explicitly defined retry policy will be used.
- Failed inference results, task timeouts, retry exhaustion, and recovery of pending tasks after Server restarts will be addressed within the agreed M6G scope.
- Tasks will be retried where appropriate and transitioned to `failed` when their retry allowance is exhausted.
- A comprehensive distributed recovery system is not required for the initial release.
- No speculative failure scenarios, infrastructure, or additional features will be introduced without an explicit design decision.

**What we do now:**

Complete M6G incrementally, addressing one agreed item at a time. Agree on the design before implementation and do not expand the scope without an explicit decision.

Anything beyond the agreed first-release requirements remains deferred. This deferred work is not a blocker for the initial release.

**Revisit:** During production-readiness review or when planning multi-server and distributed deployment support.

## Punch Item 5 — Inference Task Retry and Automatic Recovery

**Status:** Deferred

**Description:**

Revisit automatic retry and recovery of inference tasks that fail during processing or dispatch.

The initial VISP release will record unsuccessful inference attempts and mark the corresponding tasks as failed. Automatic retries and recovery mechanisms are intentionally excluded.

**Future considerations:**
- Define a retry policy, including retry limits and retry intervals.
- Implement Server-managed retry scheduling.
- Determine how pending and failed tasks can be recovered and redispatched.
- Evaluate recovery behaviour after Server restarts and Engine interruptions.
- Prevent duplicate processing and result persistence during retries.
- Consider more comprehensive messaging and distributed recovery mechanisms.

**Current Decision:**

- Automatic retries are not part of the initial VISP release.
- When the Engine reports an unsuccessful inference result, the Server reads the optional `failure_reason` RabbitMQ header and logs the task ID and failure reason.
- The Server marks the corresponding inference task as `failed`.
- The Server acknowledges the RabbitMQ message after successfully handling the failure.
- No retry scheduling, retry-related database migrations, or additional retry infrastructure will be introduced.
- Existing task lifecycle statuses remain unchanged.

**What we do now:**

Handle unsuccessful inference results by logging the failure, marking the task as `failed`, and acknowledging the message.

Retry policy and automatic recovery are deferred to a future release. This deferred work is not a blocker for the initial release.

**Revisit:** When planning a future release that introduces automatic inference retry and recovery.

## Punch Item 6 — RTSP Camera Reconnection and Recovery

**Status:** Outstanding

**Description:**

Implement automatic reconnection and recovery when an RTSP camera connection is interrupted.

The current VISP Camera Acquisition implementation detects and reports camera disconnection, but the acquisition worker terminates when the RTSP stream is lost. Automatic reconnection and resumption of frame acquisition are not implemented.

**Future considerations:**
- Define reconnection behaviour, including retry intervals and handling repeated connection failures.
- Implement automatic reconnection to the configured RTSP camera.
- Resume frame acquisition after a successful reconnection.
- Ensure camera health reporting accurately reflects disconnection and recovery.
- Evaluate behaviour when the camera or VISP Server is temporarily unavailable.
- Verify recovery through integration testing with interrupted and restored RTSP streams.

**Current Decision:**

- Camera disconnection is currently detected and reported to the VISP Server.
- The acquisition worker does not automatically reconnect after losing the RTSP stream.
- Automatic reconnection and recovery remain outstanding work.
- FR-004 requires camera reconnection and recovery for the initial release.
- This functionality must be implemented before the initial release is considered complete.

**What we do now:**

The current implementation reports camera disconnection, but requires the acquisition component to be restarted to resume acquisition after an RTSP interruption.

Automatic reconnection and recovery remain outstanding and are required for the initial release.

**Revisit:** During completion of the initial release, before Milestone 4 can be considered fully complete.

## Punch Item 7 – Test Suite Review and Standardization

**Objective:** Review and improve the consistency, organization, and maintainability of the existing automated test suite.

**Work:**
- Review existing tests across the project.
- Standardize test setup, fixtures, and cleanup conventions.
- Refactor oversized tests that are difficult to follow and understand.
- Improve test organization and readability.
- Ensure consistent testing practices across packages.

**Status:** Outstanding

---

## Punch Item 8 – Package Organization and Documentation

**Objective:** Review package responsibilities and organization across the project and establish supporting package documentation.

**Work:**
- Review existing package boundaries and responsibilities.
- Review the placement of functions and types within their respective packages.
- Reorganize packages and move functions where justified.
- Establish a package reference document describing package responsibilities and organization.

**Status:** Outstanding

---

## Punch Item 9 – Image Retention and Availability Verification

**Objective:** Verify consistency between image availability metadata in PostgreSQL and the actual availability of image objects in SeaweedFS.

**Work:**
- Investigate discrepancies between the `file_available` state of Image records and the actual availability of their corresponding objects in SeaweedFS.
- Verify image retention and deletion behaviour.
- Identify the cause of any inconsistencies between database metadata and object storage.
- Correct any identified issues.
- Add automated tests covering image availability and retention behaviour.

**Status:** Outstanding

