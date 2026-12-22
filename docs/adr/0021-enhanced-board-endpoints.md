# 0021. Board issues from the enhanced endpoints

Date: 2026-12-22

## Status

Accepted

## Context

Atlassian removes `GET /rest/agile/1.0/board/{id}/issue` and
`…/sprint/{id}/issue` on 30 January 2027 (CHANGE-3193). The replacements are the
same paths under `/rest/software/1.0`. On a scrum and a kanban board both gave
the same issues, order and fields. What differs:

- Pages follow a `nextPageToken`; there is no `startAt` and no `total`.
- One page can hold more than 50 issues.
- Atlassian documents that recent updates may be missing from this kind of
  search. `reconcileIssues` takes up to 50 issue ids to return as they are now.

The other endpoints jiraffe uses were not deprecated in the API specs of this
date.

## Decision

- Use the two replacements. Everything else stays where it is.
- Ask for 500 issues a page. Jira sends fewer when it wants to; only the token
  says whether there is more.
- **Issues changed through `e` go into `reconcileIssues`** on every later load of
  that board in the session, so a reload does not show the old status or
  assignee.
- When the 1000-issue cap cuts a board off, the title says `n of 1000+ issues`.
  There is an approximate-count endpoint, but an exact-looking number that may
  be wrong is not worth an extra request.

## Consequences

- A board of 129 issues loads in one request instead of three.
- A change made in the browser can take a moment to show after `R`.
- The checklist still needs its own search: the new endpoints ignore the
  `properties` parameter too.
