# Employee authorization extension: research and implementation plan

Research date: 2026-12-01. Repository baseline: `839f82657348f1aa1d85a132e7fb4a3350abc378`.

Status: implementation approved by the user on 2026-12-01; development is in progress. This report records the original static analysis, before implementation. Recommendations below are deliberately distinguished from observed behavior. This is an implementation roadmap, not a claim that every route is already secure under the proposed policy.

## 1. Recommendation

Extend the existing project permission system with a restricted Employee grant for users and teams, retain Read=0, Write=1, Admin=2, and introduce explicit task self-management metadata. Resolve project access using the existing inheritance policy, then derive task-specific capabilities from the effective project role, stored self-management owner and current assignments. Do not introduce generic RBAC, per-task ACL tables or bitmask storage for this business requirement.

Use Write for managers who need task management and Admin for managers who also manage sharing. Existing Write can modify project configuration; preserve this behavior rather than relabeling it as a new, task-only Manager role. A distinct manager-without-project-configuration role would be separate scope. Project ownership and instance administration retain their existing special treatment.

All grants remain project-scoped. Assignment or self-management ownership alone never grants visibility or membership. An Employee grant is not a deny rule: an effective Write or Admin grant supersedes Employee restrictions.

## 2. Observed architecture and evidence

All paths below are relative to the repository root and refer to this baseline.

| Area | Source and observed behavior |
|---|---|
| Permission enum | `pkg/models/permissions.go`: `PermissionRead=0`, `PermissionWrite=1`, `PermissionAdmin=2`, Unknown=-1. `isValid` and `UnmarshalJSON` explicitly allow known values. No Employee or Update role exists. |
| Project authorization | `pkg/models/project_permissions.go`: `CanRead`, `CanWrite`, `IsAdmin`, `CanUpdate`. Project writes check live project existence and archival, with an instance-admin exception; owners have full access. Sharing needs Admin. |
| Effective grants | `pkg/models/project_access.go`: `projectAccessCTE` takes MAX across direct user/team/owner grants at each project. `projectAccessSelect` uses the nearest ancestor grant, except inherited Admin is sticky. `project_ancestors` supplies ancestry. This is not a union of all ancestor permissions. Results are session-memoized. |
| SQL visibility | `projectAccess.cond`, `condViaSubquery`, `projectIDsWithPermissionCond`: numeric comparisons and BETWEEN implement minimum permissions. Large ID sets use a subquery after 1,000 IDs. These two paths must remain equivalent. |
| User/team grants | `pkg/models/project_users.go`, `project_team.go`, their permission files, and `pkg/routes/api/v2/project_users.go`, `project_teams.go`: permission fields currently cap at 2; model validation and API schemas require revision for Employee. |
| Task authorization | `pkg/models/tasks_permissions.go`: update/delete/write share `canDoTask`, which checks project Write, plus destination Write on a project move. Creation checks project Write. Read checks project visibility. Creator and assignee identity do not restrict writes today. |
| Task metadata | `pkg/models/tasks.go`: `CreatedByID` persists creator, `CreatedBy` is its API expansion, `Assignees` is a relation expansion; no persistent self-management/control field. Creation overwrites creator from auth. |
| Locked mutation layer | `tasks.go`: `lockTaskForWrite`, `lockViewsAndTasksForWrite`, `updateSingleTaskInViews`, `updateTasks`. Authorization is checked again after locking, presently as project Write. Updating only Can* methods would leave Employee operations blocked here. |
| Task lifecycle | `tasks.go`: create batching, assignee updates, task indexes, project moves, bucket synchronization, reminders, `updateDone`, recurring date/checklist resets, delete/trash and commit events. Reuse these paths. |
| Bulk updates | `pkg/models/bulk_task.go`: `CanUpdate` requires Fields and project Write for each source and destination; `Update` delegates to `updateTasks`. Authorization must become per-task/per-field without losing atomicity. |
| Assignments | `pkg/models/task_assignees_permissions.go`: single and bulk assignment use `canDoTaskAssingee`, presently project CanUpdate. Task update code also processes assignees; dedicated endpoints are not the only entry. |
| Kanban | `pkg/models/kanban_task_bucket.go`: `TaskBucket.CanUpdate` uses task CanWrite; `Update` locks views/tasks. `updateTaskBucket` checks bucket/view correspondence and limits and handles done/recurrence/reminders/events. `pkg/models/task_position.go` also checks task CanUpdate and view membership. |
| Related resources | `task_comment_permissions.go`, `task_attachment_permissions.go`, `label_task_permissions.go`, `task_relation_permissions.go`, `reaction_permissions.go`: share task write/update/create checks in different combinations. Attachment creation reuses task CanCreate: simply permitting Employee task creation could expose attachments on other tasks. |
| API handlers | `pkg/web/handler/` Do* wrappers invoke model Can*. `pkg/routes/api/v2/tasks.go` provides GET/POST/PUT/DELETE; `huma.go:EnableAutoPatch` synthesizes PATCH via GET-to-PUT. PATCH already exists indirectly; the update handler receives a full task representation. |
| CalDAV | `pkg/routes/caldav/listStorageProvider.go`: collection-level CanWrite, task CanCreate/CanUpdate/CanDelete, task Update and label/relation synchronization are separate gates. It cannot be assumed to inherit a new partial-update policy automatically. |
| Frontend | `frontend/src/views/tasks/TaskDetailView.vue` computes canWrite as max_permission > READ and passes it to many properties and shortcuts. `components/project/views/ProjectKanban.vue` similarly combines bucket configuration, task drag and task creation under project canWrite. These must become separate capabilities. |
| Frontend data | `frontend/src/client/queries/tasks.ts` normalizes task data and notes max_permission is present only on read-one. `client/queries/contextMutation.ts`, `client/problem.ts`, `client/queryClient.ts` provide rollback/error handling. `constants/permissions.ts` has three numeric roles; `components/sharing/SharingList.vue` renders those roles. |

Read repository `AGENTS.md`, API, testing, git workflow and supported database instructions. Implementation must invoke crudable, migration and api-v2-routes skills for their respective code areas. Generated frontend clients must be regenerated, not edited. New routes belong on v2; authorization fixes must cover existing v1 surfaces as well.

## 3. Review of upstream issue #3442

The [FGAC proposal and discussion](https://github.com/go-vikunja/vikunja/issues/3442) suggests field capabilities and frontend capability output. Its initial bitmask design was followed by a relational ACL revision. The maintainer objected to bit shifts, distinguished entity and field permissions, identified this as a Pro roadmap area, and subsequently requested clearer user outcomes. The discussion also raises implicit assignee completion rights. It is not approval of a concrete implementation.

Adopt capability-oriented API/UI boundaries and explicit assignee status rules. Defer universal ACL tables, inheritance breaks and removal of legacy permissions. Those are larger compatibility changes than this task requires. The proposal's initial four-tier mapping and inheritance description do not match this checkout. Confirm upstream direction before implementation; a narrowly scoped fourth role may still conflict with upstream product plans.

## 4. Permission representation and inheritance

Proposed wire/storage value: Employee=3, appended without renumbering existing records. This is an identifier, not a privilege rank. Explicit semantic order is Read < Employee < Write < Admin. Do not use integer ordering for authorization once 3 exists.

Replace numeric MAX/range behavior with role-to-rank mapping in SQL and Go and map back to stable wire values. Preserve nearest-grant inheritance and sticky Admin. At a single project, select the strongest user/team grant by semantic rank. Examples:

- Direct Employee plus same-project team Write => Write; Employee plus Read => Employee.
- Parent Write plus explicit child Employee => Employee on child; this preserves nearest-grant behavior.
- Parent Admin plus child Employee => Admin; demotion requires removing inherited Admin too.
- No membership => no task rights, even for an assignee or self-management owner.

Audit `permissions.go`, share validators/schema maxima, project_access CTE MAX/CASE literals, `cond` >=, `condViaSubquery` BETWEEN bounds, link-share comparisons, max_permission consumers, frontend comparisons and permission normalization. Search the whole repository, not only models, including generated schemas, tests, integrations and MCP. Retain the old role values in API responses. Keep invalid enum values invalid; do not make a generic 0..3 range valid everywhere.

Employee is assignable only to real users and teams. Reject it for public link shares. Separate validation by grant subject, because the common enum is also used for links. Preserve API-token scope intersection, bot/service identity handling and existing Read/Write/Admin link behavior. A link's SharedByID must never confer employee ownership rights.

## 5. Task ownership model and explicit rules

Creator is historical provenance; assignment is current work allocation. Neither records management takeover. For example, an employee-created task reassigned by management and later assigned back has the same creator/assignee pair as before takeover. Current manager status of the creator is also not creation-time intent. Existing metadata is insufficient for durable rules.

Add `self_managed_by_id BIGINT NOT NULL DEFAULT 0` to tasks. Zero means controlled by management/legacy, not self-managed. A positive value names the user authorized to self-manage, conditional on project role and sole self-assignment. Creator remains unchanged. This single field represents both control mode and owner; no second boolean is necessary. Expose read-only metadata and server-computed capabilities; never bind writable ownership through generic task payloads.

Recommended rules, subject to approval:

| Case | Rule |
|---|---|
| Employee creates | Server sets creator and self-management owner to actor and assigns exactly that actor atomically. Reject explicit foreign/multiple assignments, forged creator/control metadata and cross-project nested creations. Omitted assignment is filled by server. |
| Self-managed edit/delete | Employee must be the stored self-management owner and sole assignee, with current Employee access. May edit normal task attributes, complete and soft-delete. Cannot delegate, remove self, transfer control or move project. |
| Manager-created or controlled task | Employees currently assigned may change done and permitted bucket/position operations only. Others have read only. Unassigned tasks are read only for Employees. |
| Manager edits employee task | Ordinary attribute edits retain self-management. Taking control should be explicit, rather than silently triggered by correcting a typo. If the business expects every manager edit to lock the task, change this policy before implementation. |
| Manager changes assignment | Any effective assignee-set change on a self-managed task clears self-management permanently in that transaction, including removal/addition of a second assignee. Reassigning back does not restore it. Unchanged set is not takeover. |
| Multiple assignees | Never employee self-managed. Every assigned Employee may change shared status/bucket; none may edit attributes/delete. Completion affects the whole task, not individual assignees. |
| Promotion/demotion | Evaluate current effective role each request; do not rewrite historic creator. Promotion grants existing Write/Admin powers. Manager-created tasks remain controlled after demotion; original self-management survives ordinary promotion unless takeover occurred. Demoted author gets only assignee status rights on controlled tasks. |
| Removing self | Forbidden for Employees, including on self-managed tasks. Managers may remove assignments and revoke completion rights. |
| Project move | Managers require existing source and destination write rights. Clear self-management on an actual cross-project move to avoid carrying employee edit rights into a new management context. Employee moves denied, including bulk and drag-to-project. |
| Duplicate | Employee may duplicate only own self-managed task, into the same project, as a new self-managed task with sole self-assignment. Manager duplicates create controlled tasks, preserving existing duplication content behavior where authorized. Never blindly copy ownership or foreign assignments. |
| Recurrence | Current implementation advances the existing task rather than creating a distinct iteration. Retain ownership and assignment. Permit derived date/reminder/checklist changes caused by authorized completion; do not permit those changes as employee input on a controlled task. |
| Membership loss/user deletion | Ownership never grants access. Missing/inactive ownership is not reassigned to another employee automatically. Managers can manage orphaned tasks. |
| Legacy task | Default controlled. Do not infer self-management from creator=current sole assignee. Allow an Admin-reviewed classification process before switching employees from Write to Employee. |
| Trash | Employee soft-delete/restore only own eligible self-managed tasks. Permanent deletion remains existing Admin-only. Bulk trash operations must check each task. |

Employee “personal” tasks remain visible to all project readers under the requested matrix; this does not introduce private tasks. Self-management means control, not confidentiality.

## 6. Schema and migration strategy

Use one additive task column, no new permission table: existing users_projects/team_projects integer permission columns can store Employee. No role data rewrite. An index on self_managed_by_id is unnecessary for per-task checks; add one only if an actual query needs it. Match existing bigint conventions and user-deletion handling; do not introduce a foreign-key pattern inconsistent with the repository.

Migration defaults all live and trashed tasks to zero. Test MySQL 8.0, MariaDB 10.2, PostgreSQL 9.5 and SQLite 3.25 semantics per `.agents/docs/databases.md`, including populated databases. No minimum-version increase. Preserve export/import/backup ownership semantics explicitly: portable imports must not trust raw source user IDs. Employee imports create only self-managed/self-assigned tasks or are rejected; broader imports stay manager-only. A reviewed legacy adoption action, if needed, must be v2 and restricted to Admin, validating owner membership and sole assignment.

Rollout: deploy schema and fully covered backend enforcement before granting Employee; deploy generated client and UI capability support together. Do not roll back to an old server while Employee=3 grants exist: old MAX comparisons can mask Admin or discard valid access. Remove/convert new grants and reconcile task ownership before downgrade. Old clients may not understand role 3; document support requirements and never send a fallback Write value.

## 7. Backend implementation plan and bypass audit

Introduce a small model-level task policy evaluator returning explicit operations (read, edit attributes, set done, move bucket, reorder, delete, restore, assign, duplicate, move project, mutate related resources). It takes authenticated subject, effective project permission, locked persisted task and persisted assignees. Capabilities are computed, never trusted from requests. Reuse batched project access resolution and assignee loading for collections; avoid per-task SQL queries.

Keep `Task.CanWrite` meaning full task mutation rather than “can change anything.” `CanUpdate` must evaluate the requested mutation; related resources should call explicit policies, not infer rights from generic CanUpdate on a stub Task. Creation must receive server-created self-assignment context without granting standalone assignment rights. Replace locked project-Write gates with operation-aware checks while preserving view/task lock order, moved-task race detection and session memo invalidation. Assignment/control changes must serialize with status and task edits. Define whether concurrent membership revocation takes effect at transaction start or commit; at minimum ensure stale cross-request capabilities are never authoritative.

Authorize the entire client mutation before applying any write, emitting events or creating associated records. Mixed allowed/forbidden requests return 403 atomically; do not silently drop forbidden modifications. Reject unknown mutation fields rather than letting newly added fields accidentally become Employee-writable. Treat `done_at`, creator, ownership, identifiers and timestamps as server-managed. Employee-controlled-task status input is `done`; bucket and position have separate validated operations. Percent-done is an attribute, not implicitly completion, unless explicitly approved.

Normalize the effective intended changes against locked stored data, including zero/null/omitted values, rich text, reminders and assignee sets. Legacy full-task requests can echo unchanged attributes without gaining permission to modify them. The current synthesized AutoPatch merges GET into PUT and loses original field-presence information; do not assume the model sees the original PATCH. Prefer an explicit task PATCH using typed optional fields and a field list feeding existing `updateSingleTaskInViews`, plus shared delta authorization for legacy full updates. Check JSON Patch and merge-patch content types, no-op behavior, 304, format conversion and conditional requests. Preserve existing legacy update semantics where possible. Any replacement must avoid authorizing a stale merged snapshot that overwrites a concurrent manager edit. Return a consistent forbidden-field error compatible with domain error translation and ApiError.

Apply authorization before lifecycle transformations, then run existing trusted recurrence/bucket/reminder logic. Server-derived mutations are permitted consequences of an approved action, not additional client permissions. Avoid second persistence implementations or a global internal “skip authorization” flag.

The following inventory is a mandatory implementation gate, not permission to assume unlisted custom routes are safe:

| Surface | Routes/code to inspect and required coverage |
|---|---|
| v2 task CRUD | `pkg/routes/api/v2/tasks.go`: GET `/tasks/{task}`, GET by project index, POST `/projects/{project}/tasks`, PUT and synthesized PATCH `/tasks/{task}`, DELETE `/tasks/{task}`. Both read variants must export matching capabilities. |
| Bulk create/update | `pkg/routes/api/v2/bulk_task.go`: PUT `/tasks/bulk`; `pkg/models/bulk_task_create.go` and its registrar/callers. Enforce each task and every field, including creation assignees; preserve all-or-nothing behavior. |
| Assignment | `pkg/routes/api/v2/task_assignees.go`: GET/POST `/tasks/{task}/assignees`, DELETE `/tasks/{task}/assignees/{user}`, plus bulk assignment and embedded Task assignees in all versions. Validate target users' project access using existing logic. |
| Kanban/reorder | `pkg/routes/api/v2/task_bucket.go`: PUT `/projects/{project}/views/{view}/buckets/{bucket}/tasks`; `task_position.go`: PUT `/tasks/{task}/position`. Validate actual task project and view/filter membership, not only URL project. Bucket creation/title/limits/deletion stay project configuration, unavailable to Employee. |
| Duplication/trash | `task_duplicate.go`: POST `/tasks/{task}/duplicate`; `task_trash.go`: restore, permanent and bulk deleted-task routes. Inspect project duplication and restore cascades too; Employee cannot clone a project to manufacture broader rights. |
| Related entities | All attachment upload/delete, comment create/edit/delete, label attach/detach/bulk, relations/subtasks, reminders, reactions and time entries. Preserve resource-specific author/owner gates. Check both ends of relationships. A shared label edit can affect other tasks and is not authorized by owning one task. |
| Sharing/configuration | User/team routes in `project_users.go`, `project_teams.go`; link shares, views, buckets, project settings/reparenting, webhooks and project creation under a parent. Employee never acquires project CanWrite or Admin. |
| Other interfaces | Existing Echo v1 routes in `pkg/routes/routes.go` and `pkg/routes/api/v1/`; CalDAV CRUD and labels/relations; MCP typed tools/catalog actions in `pkg/modules/mcp/`; API tokens, bots, imports and project duplication. Trace direct Create/Update/Delete calls that bypass Do* wrappers. Enforce model policy, intersect token scopes, test actual interface entrypoints. |
| Read and event output | Collections, boards, saved filters/favorites, websocket messages and exports must retain project visibility checks. Actor-specific capabilities must never be broadcast from the originating user's response to other users. Recompute or invalidate recipient caches. |

Capabilities should be present consistently in detail, collection and Kanban task responses and mutation results; include project create/configure/share capabilities separately. Keep legacy max_permission for compatibility but update new UI consumers to use capabilities. Actor-dependent capability representations require appropriate private cache behavior and ETag variation/invalidation when membership, assignment or ownership changes, even when the task Updated timestamp does not. Do not store capabilities in the DB.

## 8. Frontend implementation plan

Regenerate `frontend/src/client/generated` through `mage generate:frontend-client`. Adapt query response types and normalizers in `client/queries/tasks.ts` and project queries so absent capabilities cannot accidentally grant new permissions. Put shared capability-reading helpers in one place; never reconstruct task ownership policy from creator IDs in components.

Replace the broad TaskDetailView canWrite switch with per-property and per-action flags. Self-managed tasks show normal attribute editing and delete. Controlled assigned tasks show static title/description/dates/priority/assignees and only permitted completion/bucket controls. Other employees' tasks remain readable. Preserve read-only values, including descriptions/checklists, without exposing editing through keyboard shortcuts, context menus or rich-text interactions.

Update AddTask/TaskForm and quick-add parsing so Employee creation defaults to self and cannot select another assignee. Backend remains authoritative; UI auto-assignment is feedback, not enforcement. Cover indented subtasks and pasted/bulk creation. Update EditAssignees, list inline completion, table/date editing, Gantt scheduling, task cards, bulk menus, duplication, defer and drag-to-project actions. Readonly own-assignee display is separate from ability to assign others.

In ProjectKanban split configure-buckets, create-task, move-card and reorder-card rights. Enable dragging per task, not through project-wide Write. Prevent other cards from starting a drag; retain bucket limits and destination validation. Manual moves are allowed; filter-derived buckets should retain their existing semantics and must not become an indirect deadline/priority editor for Employees. Keep server-required position normalization as trusted maintenance, even when it adjusts neighboring rows.

Add Employee to UserSharing/TeamSharing/SharingList and normalization/translations; omit it from LinkSharing. Display effective access clearly enough that Admins understand team Write supersedes Employee and inherited Admin prevents demotion.

Use existing context mutation rollback and ApiError handling. On 403 restore optimistic checkbox/card/position state and refresh affected task capabilities; preserve board pagination rather than indiscriminately refetching all boards. Handle session changes through existing request-context fences. Show one clear error, not duplicate global and component toasts. Permission revocation while a form is open must be denied server-side and reflected after refresh.

## 9. Testing strategy and existing anchors

Build a table-driven authorization fixture spanning Manager Write, Manager Admin, Employee self-managed, Employee assigned controlled, Employee unrelated, Read-only, no membership, project owner, instance admin and link auth. Run each matrix action with positive and negative cases and assert persisted state. Employee Read covers all visible tasks; ordinary Write/Admin behavior remains unchanged. Existing fixtures are in `pkg/db/fixtures/`.

Existing tests to extend rather than replace:

- `pkg/models/permissions_test.go`: TestPermissionJSON and null permission validation.
- `pkg/models/project_access_test.go`: TestGetProjectAccessForUser, NearestGrantWins, OutOfEnumGrantIsNoGrant, TestProjectAccessCond and session invalidation tests; also project_permissions_multiple_teams_test.go and project_permissions_subproject_test.go.
- `pkg/models/tasks_test.go`, bulk_task_test.go, bulk_task_create_test.go, task_assignees_test.go, task_duplicate_test.go, task_trash_test.go, task_reminder_test.go and task_created_notification_test.go.
- `pkg/models/kanban_task_bucket_test.go`: TestTaskBucket_Update/CanUpdate; task_position_test.go and task_position_view_test.go.
- `pkg/models/task_write_race_test.go`: TestTaskChildWrites_TaskMovedToForbiddenProject; task_relation_write_race_test.go, task_view_lock_test.go and task_relation_authz_test.go.
- `pkg/webtests/huma_bulk_task_test.go`, huma_task_bucket_test.go, huma_bucket_test.go and CalDAV tests; `pkg/caldavtests/` integration coverage.
- Frontend TaskDetailView.test.ts, ProjectKanban.test.ts and `client/queries/tasks.test.ts` for justified cache/race cases; browser behavior belongs in `frontend/tests/e2e/`.

Required new test groups:

1. Every permission-matrix cell through model policies and real HTTP requests; no UI involved. Include PUT/PATCH/v1 and independent bucket/assignee endpoints.
2. Controlled-task attack payloads: done plus description/deadline/priority/title/assignees/project/owner; zero/null/empty resets, unchanged echoed fields, unknown fields, forged IDs and timestamps. Reject the whole request and verify no event, notification or related-row side effect.
3. Creation attacks: omitted assignment, self, other, multiple, bulk, quick-add/subtasks, duplicate/import. Assert exactly one self-assignment and trusted creator/control owner for Employees.
4. Membership combinations: direct/team at same and different ancestor depths; strongest same-level grant, nearest override, sticky Admin, promotion/demotion, revoke access while editing; equivalent SQL behavior above/below 1,000-ID cutoff. Invalid grant values and Employee link rejection.
5. Task control transitions: manager attribute edit retains ownership; assignment change clears it, reassignment back does not restore; multiple assignees; remove self attempt; project move clears ownership; deleted user and lost membership.
6. Lifecycle regression: default/done buckets, reopening, WIP limits, recurring date/reminder/checklist side effects, relative reminders, timestamps, project indexes, trash/restore and duplicate content. Compare allowed manager behavior against existing fixtures. Assert transaction rollback on a mixed bulk batch.
7. Concurrency: assignment/takeover/project move racing status/edit/delete; stale PATCH snapshot racing manager edits; memo invalidation after same-session share changes. Lock order must remain deadlock-safe.
8. Bypass tests for CalDAV, MCP/token scopes, attachments, relations, labels and all bulk routes. Check other-task IDs in a permitted view URL and links to inaccessible tasks. A blanket Employee denial on an unsupported protocol may be a temporary documented limitation, not completion of the requested feature.
9. Migration compatibility: existing roles/records retain behavior, all legacy ownership defaults to zero, populated trash, export/import ID mapping and rollback prerequisites.
10. Browser tests with separate manager and two employee sessions: create/reload, self-edit/delete, assigned controlled status/drag success, restricted fields readonly, other-task drag forbidden, sharing hidden, 403 optimistic rollback. Check stored API state after reload. Use asymmetric positions (100/250/300) so reorder assertions can fail.

Run backend checks through mage with saved logs, scoped first then required suites. Use the run-e2e-tests skill and `mage test:e2e`; never direct pnpm e2e. Frontend typecheck must compare normalized errors against baseline per repository instructions. Run appropriate backend/frontend/style lint before committing implementation. No test execution is needed to validate this documentation-only research artifact.

## 10. Compatibility and upstream maintenance

The smallest defensible change is one role identifier, one task column and a shared policy/capability layer integrated into current mutation paths. The authorization surface is still broad: AutoPatch, task locks, ancestry SQL, CalDAV and related resources are high-risk merge areas. Keep feature code concentrated, avoid unrelated refactors/dependencies, and maintain an explicit checklist of every task mutation consumer.

Do not change existing Read into Employee or infer rights from assignment for Read users. Do not make Employee a project writer. Keep existing Write and Admin semantics and public-share behavior. Existing task creator, assignee, recurrence, notification and Kanban records remain intact. Added capabilities should be additive response fields. Role 3 is an opt-in API/client compatibility change and must be documented.

Upstream issue direction favors a broader capability model and has not accepted this narrower fourth-role extension. Obtain a maintainer/product decision on packaging and licensing before investing in merge-ready implementation; this plan neither changes nor bypasses license checks. Design the small policy evaluator so a future upstream capability provider can replace the role mapping without rewriting lifecycle logic.

## 11. Dependency-ordered milestones

| Order | Deliverable and exit criterion |
|---|---|
| 1 | Approve the business rules below, upstream/product scope and manager role mapping. Freeze an operation/field inventory, including secondary resources and protocols. |
| 2 | Add semantic permission ranking and regression tests while preserving all old values/inheritance; prepare Employee validation and user/team-only representation. No grants enabled until enforcement is ready. |
| 3 | Add ownership migration, serialization/import rules and transaction-safe creation/control transitions, with legacy default and migration tests. |
| 4 | Implement shared task operation policy, locked rechecks and atomic field authorization in existing lifecycle paths; test core matrix and recurrence. |
| 5 | Integrate every secondary mutation and protocol, bulk, duplication/trash and race protection; complete bypass audit. This gates enabling Employee grants. |
| 6 | Export consistent capabilities, define PATCH/full-update and cache contracts, regenerate SDK; verify detail/list/board parity and token/link restrictions. |
| 7 | Implement Employee sharing and task UI, per-card Kanban, shortcuts, errors/rollback and browser tests. |
| 8 | Run full regression/security/multi-DB validation, review performance and compatibility, trial with representative projects; Admin reviews legacy ownership and grants before production rollout. |

These are dependency stages rather than independently deployable partially enforced features. Keep Employee assignment disabled until all backend mutation paths are covered.

## 12. Decisions requiring approval

1. Accept Employee=3 with explicit rank mapping and existing nearest-grant/sticky-Admin inheritance? A role cap that overrides Write from any team would be a different model.
2. Does manager editing preserve self-management (recommended), or immediately transfer control? Is an explicit take-control/release action needed? Release should be manager-only, require a sole eligible assignee and never restore automatically.
3. Accept all assignment changes and cross-project moves clearing self-management? Should managers instead be able to preserve it deliberately?
4. Accept global completion by any of multiple assignees? Per-person completion would require a separate workflow/data model.
5. Which secondary actions are allowed on controlled assigned tasks: comments, reactions, attachments, time logging or personal reminders? Recommended initial policy: status/bucket only; self-managed tasks get normal related-resource edits subject to existing resource checks. Shared labels and relations need separate limits to prevent affecting other tasks. This decision must precede implementation.
6. Is percent_done a restricted attribute (recommended)? Are all existing buckets valid employee destinations, or do some represent manager approvals? The latter needs additional transition policy.
7. Accept Employee self-duplication only and no cross-project moves, plus self-only restore and Admin-only permanent deletion? These extend beyond the supplied matrix and need explicit agreement.
8. Accept conservative legacy classification with an Admin-reviewed adoption step? Approve the import/export mapping and downgrade policy.
9. Do managers use existing Write/Admin roles, including Write's existing project-configuration rights? Is upstream Pro alignment required for this deployment?
10. Approve explicit task PATCH plus legacy full-payload delta authorization, including unchanged forbidden-field echoes, and the concurrency/cache consistency contract? Require supported CalDAV clients to work for status edits or explicitly defer that interface?

The user approved the recommended decisions and authorized implementation. Employees may also comment, attach files, log time and manage reminders on assigned management-controlled tasks. The focused extension is acceptable regardless of the broader upstream proposal. Remaining optional product features (such as explicit ownership adoption UI) must not be confused with approval to bypass existing license checks.
