# Employee authorization implementation

This change implements the approved restricted Employee project role for individual users and teams. Existing role identifiers remain Read=0, Write=1 and Admin=2; Employee uses identifier 3, with semantic rank between Read and Write. Employee is unavailable for public links. Existing nearest-project-grant inheritance and sticky inherited Admin are retained. A same-project Write/Admin grant from another membership supersedes Employee restrictions.

Managers use existing Write access for task management and Admin access for sharing. To give an employee restricted access, select Employee in the project user/team sharing settings. Remove conflicting Write/Admin grants if that person should be restricted. Existing Write/Admin public links also retain their broad permissions for anyone holding the link; use user/team Employee grants for restricted access.

New tasks created with effective Employee access are assigned solely to their creator and receive a server-controlled `self_managed_by_id`. That employee can edit and soft-delete the task. Assignments are separate from ownership: management-controlled assigned tasks allow completion, Kanban placement, comments, attachments, reactions, reminders and the employee's own time entries, while attributes, assignment, deletion and project moves remain restricted.

Manager attribute edits retain self-management. Changing the assignee set or moving a task between projects clears self-management; assigning the task back does not restore it. Multiple assignees have shared completion rights but no employee attribute-editing rights. Current project access is checked on every operation; ownership and assignment do not grant visibility by themselves. Public links cannot acquire Employee ownership rights.

The additive migration defaults every existing task to management-controlled (`self_managed_by_id=0`). It does not infer historic intent from creator/assignee pairs. Existing tasks are therefore still fully manageable by Write/Admin users; employees assigned to them receive participation/completion rights. No automatic legacy ownership adoption or ownership-transfer UI is included.

Task responses include server-computed capabilities for the current actor. The frontend uses these for detail properties, completion, assignments, participation, card movement and Gantt scheduling. They are advisory response data, never trusted authorization input, and are omitted from task event payloads. Project configuration continues to require the existing project permissions.

Task PATCH applies JSON Patch, JSON Merge Patch or the existing shorthand format against the locked task instead of an unlocked GET/PUT merge. A mixed permitted/forbidden mutation is rejected atomically. PUT, v1, bulk operations and child-resource mutations also use model-level policy checks and locked rechecks. Existing recurrence, reminders, bucket limits and lifecycle/event code remains in use.

Downgrade requires removing/converting Employee grants before running an older server, which treats role identifier 3 as invalid and uses numeric permission ordering. Update the server and frontend together. The schema follows existing cross-database bigint/partialSync conventions; local automated validation uses SQLite, not separate MySQL/MariaDB/PostgreSQL instances.

Validation completed locally:

- Full backend feature suite (`mage test:feature`, SQLite), including permission inheritance and task lifecycle regressions.
- Focused HTTP/model/migration authorization tests, including mixed-field rejection, assignment restrictions, management takeover, recurrence, shared labels and bucket moves.
- 71 focused frontend tests across task mutations, sharing, task detail, Kanban and Gantt.
- Two Playwright employee flows through `mage test:e2e`: self-managed editing/assigned completion, and restricted Kanban drag-and-drop, verified after reload.
- Frontend typecheck, generated client regeneration, backend lint and frontend lint (14 existing prop-default warnings; no lint errors).

The full web API suite (`mage test:web`) also passed after restoring PATCH null/no-op compatibility and updating the legacy payload assertions. Separate minimum-version database services were not exercised locally.
