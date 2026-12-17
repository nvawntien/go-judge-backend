"""Read-only onboarding CI predicate. Local contract/lifecycle validators never call GitHub."""
REQUIRED=[*(f'Go checks ({m})' for m in ['pkg','services/auth','services/problem','services/submission','services/notification','workers/judge']),*(f'Build image ({m})' for m in ['auth-service','problem-service','submission-service','judge-worker','sandbox','website']),'Frontend checks','Envoy routing and authentication','Compose configuration','Deployment script checks','PostgreSQL integration suites','Judge benchmark harness','Notification foundation contracts','openspec validate']
def verify_check_runs(source,rows):
    for name in REQUIRED:
        matches=sorted((r for r in rows if r['name']==name or r['name'].endswith(' / '+name)),key=lambda r:r['id'],reverse=True)
        assert matches,'missing base CI: '+name
        row=matches[0]
        assert row['head_sha']==source and row['status']=='completed' and row['conclusion']=='success','base CI incomplete/failed: '+name
