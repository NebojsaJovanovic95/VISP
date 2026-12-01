### Image-Triggered Inference Scheduling

Inference scheduling is performed by the VISP Server when a newly acquired image is received and successfully stored.

The image-reception workflow is responsible for:

1. Saving the received image to file storage.
2. Creating the corresponding image record in the database.
3. Retrieving the active CameraSubscription assignments associated with the image's camera, including their Subscription and Model configuration.
4. Retrieving the latest relevant inference task for each assignment.
5. Evaluating each assignment's inference schedule and maximum acceptable image age.
6. Creating inference tasks for assignments that are due and have an eligible image.
7. Publishing the resulting inference jobs to the Messaging System.

Scheduling is camera-specific. Only assignments associated with the camera that submitted the newly received image are evaluated.

The inference schedule is evaluated by the VISP Server using the creation time of the latest inference task for the corresponding CameraSubscription. The Camera Acquisition component does not evaluate inference schedules or determine which models should process an image.

For the initial release, scheduling state and configuration are retrieved directly from PostgreSQL. No application-level caching is introduced. PostgreSQL remains the source of truth for camera, subscription, assignment, and inference-task information.

If an assignment is due but no eligible image is available, no task is created. The assignment will be evaluated again when another image from its camera is received.

receiveFrameHandler
    |
    |-- Upload image to object storage
    |
    |-- Create image record in PostgreSQL
    |
    |-- scheduleInferenceForCamera(cameraID)
            |
            |-- Get active CameraSubscription details
            |
            |-- If none, return
            |
            |-- Get latest available image
            |
            |-- For each CameraSubscription:
            |       |
            |       |-- Evaluate interval schedule
            |       |
            |       |-- Check maximum image age
            |       |
            |       |-- If eligible, create inference task
            |
    |-- Return HTTP 201
