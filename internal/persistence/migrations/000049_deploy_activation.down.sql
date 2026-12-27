DROP INDEX deploys_latest_success_idx;

ALTER TABLE deploys
    DROP COLUMN activation_detail,
    DROP COLUMN activation;
