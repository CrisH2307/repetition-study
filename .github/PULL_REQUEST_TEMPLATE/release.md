<!-- Use for qa -> main: add ?template=release.md to the compare URL. Plain sentences first. -->

## In plain words

This release moves the PRs below from qa to main. Students will see the change after Cris merges it.

- qa commit (frozen): 
- Output of `scripts/release_check.sh` is pasted under "Evidence".

## PRs in this release (one line each)

- #

## Checklist (see docs/RELEASE.md)

- [ ] 1. Frozen: qa commit above, no merges into qa since
- [ ] 2. Every PR listed above
- [ ] 3. Size is fine (about 10 PRs or 1,500 lines at most), or Cris said go
- [ ] 4. Every PR has a current PASS or PASS+NOTES verdict
- [ ] 5. Checks are green on the frozen qa commit
- [ ] 6. Risky files checked (blast-radius proof under Evidence), or none changed
- [ ] 7. Migrations safe with the old API running, backup taken, or none
- [ ] 8. Gate G0 re-run if the checker or student prompt changed, or not changed
- [ ] 9. Dino tested the frozen qa commit and passed
- [ ] 10. API deployed on Render first, `/healthz` ok, then this PR merged with a merge commit
- [ ] 11. Live smoke test passed
- [ ] 12. Rollback section below is filled in
- [ ] 13. Tagged `release-YYYY-MM-DD`, qa unfrozen

## Rollback

- Web (Vercel): redeploy the previous good deployment. Exact buttons: TODO
- API (Render): redeploy the previous good deploy. Exact buttons: TODO
- Database: forward only. Fix with a new migration, or restore the step 7 backup.

## Evidence

<details><summary>release_check.sh output</summary>

```
paste here
```

</details>
