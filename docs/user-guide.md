# AiCam User Guide

This guide explains how to use AiCam after the service is running.

## First Run

1. Open the AiCam web UI.
2. Go to **System Settings**.
3. Add one or more recording roots.
4. Validate the path.
5. Click **Scan Cameras** to discover cameras and date folders.

AiCam stores its own database, thumbnails, snapshots, analysis tasks, labels, and
settings. It never deletes source video files during normal analysis.

## Recording Roots and Camera Discovery

AiCam discovers cameras from folders under each recording root. Each camera
folder should contain date folders such as `YYYYMMDDAM` and `YYYYMMDDPM`.

After discovery, select cameras and dates for historical backfill. Enable
directory watching when you want new files to be indexed automatically.

## Tasks

The **Tasks** page shows analysis status by camera and date. Common actions:

- **Rerun Detection**: clears AI results for selected videos and runs detection
  again.
- **Reaggregate**: keeps raw detections and rebuilds identities, appearances,
  summaries, and related statistics with current clustering settings.
- **Batch actions**: apply rerun or reaggregation to selected cameras and dates.

If a task is in `error`, open the row to inspect the message. Frequent causes are
unreadable video files, unsupported codecs, missing GPU provider, or sidecar
startup failures.

## Search

The **Search** page supports three modes:

- **Face Search**: face identity appearances or raw face detections.
- **Body Search**: body identity appearances or raw body detections.
- **Danger Event Search**: aggregated danger events or raw evidence frames.

Use the **Clustered / Raw** switch:

- **Clustered** is the daily-use view for identities, appearances, summaries, and
  management.
- **Raw** is a troubleshooting view for individual evidence frames.

Click a result to open the player. The player jumps to the hit range and can show
object overlays when the detection has stored bounding boxes.

## Face Management

The **Face Management** page shows clustered face identities. You can:

- Rename an identity.
- Assign a category.
- View related recordings.
- Open a larger face image.
- Select multiple identities and merge them into one identity.

If raw face detections exist but no identity appears, lower the minimum cluster
sample count or reaggregate after changing clustering settings.

## Body Management

The **Body Management** page shows clustered body identity candidates. Body
identity is weaker than face identity, so use it as an assistive label:

- Rename and categorize body candidates.
- Link a body identity to a face identity when you are confident.
- Merge duplicate body candidates.
- Use raw mode to inspect evidence frames.

## Danger Events

The **Danger Events** page shows rule-generated event segments. You can:

- Filter by camera, date, type, severity, and review status.
- Review event evidence and playback.
- Mark events as reviewed.
- Use raw mode to inspect the evidence frames behind an event.

Danger events are generated from person tracks, pose, region rules, and identity
evidence. Unknown identity samples do not automatically trigger identity-specific
rules such as child-alone or stranger-near-child.

## Daily Summary

The **Daily Summary** page summarizes a day of activity. Use date and camera
filters to inspect:

- Face appearances.
- Body appearances.
- Danger events.
- Activity segments.
- Identity summaries and time ranges.

Summary counts use clustered results by default.

## System Settings

System settings include:

- Recording roots and directory watching.
- Historical backfill candidates.
- Face recognition thresholds.
- Body recognition thresholds.
- Danger rule settings.
- Frame extraction mode and interval.
- Inference backend selection: automatic, CoreML, or CUDA.
- Storage and retention settings.

After changing recognition thresholds, use **Reaggregate** if raw detections are
already present, or **Rerun Detection** if detection thresholds or model inputs
changed.

## Troubleshooting

- **No cameras found**: verify the root path inside the running environment and
  the camera/date folder layout.
- **No new videos**: verify file extensions and that files are stable on disk.
- **Sidecar unavailable**: check inference status and sidecar logs.
- **CUDA unavailable**: check NVIDIA runtime, CUDA provider, and selected device.
- **Video cannot play**: confirm the source video is browser-playable or remux it
  to a browser-friendly MP4.
- **Management page looks empty but search has raw detections**: switch the page
  to raw mode, then tune clustering settings and reaggregate.
