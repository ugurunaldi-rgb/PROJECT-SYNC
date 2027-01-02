package connections

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/ugurunaldi-rgb/project-sync/state/pgstate"
	"github.com/ugurunaldi-rgb/project-sync/transfer"
)

// The limits below are from each provider's own documentation, read
// 2026-12-28. A service without a documented number has none here.
var kindLimits = map[string]transfer.Limits{
	// learn.microsoft.com/office365/servicedescriptions/sharepoint-online-service-description/sharepoint-online-limits
	OneDriveOAuth: {MaxFile: 250 << 30, MaxPath: 400},
	// developers.google.com/workspace/drive/api/guides/limits and /folder
	GDriveOAuth: {MaxFile: 5 << 40, MaxDepth: 100, FolderItems: 500_000, Daily: 750 << 30},
	// github.com/dropbox/dropbox-api-spec files.stone (upload session);
	// help.dropbox.com/organize/file-names (path)
	DropboxOAuth: {MaxFile: 1<<41 - 1<<22, MaxPath: 259},
	// Box: the plan's own limit is asked for below.
	BoxOAuth: {},
	// docs.aws.amazon.com/AmazonS3/latest/userguide/qfacts.html and object-keys.html
	S3Keys: {MaxFile: 53_652_526_080_000, MaxName: 1024, MaxPath: 1024, InBytes: true}, // 48.8 TiB
	S3Role: {MaxFile: 53_652_526_080_000, MaxName: 1024, MaxPath: 1024, InBytes: true},
	// learn.microsoft.com/azure/storage/blobs/scalability-targets and
	// .../naming-and-referencing-containers--blobs--and-metadata
	AzureConnStr: {MaxFile: 209_000_000_000_000, MaxPath: 1024, MaxDepth: 253}, // about 190.7 TiB
	// cloud.google.com/storage/quotas
	GCSAccount: {MaxFile: 5 << 40, MaxPath: 1024, InBytes: true},
}

// serviceLimits replaces the above for services reached by S3 or WebDAV.
var serviceLimits = map[string]transfer.Limits{
	// developers.cloudflare.com/r2/platform/limits
	"r2": {MaxFile: 5<<40 - 5<<30, MaxPath: 1024, InBytes: true},
	// backblaze.com/docs/cloud-storage-large-files and cloud-storage-files
	"b2": {MaxFile: 10_000_000_000_000, MaxPath: 1024, InBytes: true},
	// docs.digitalocean.com/products/spaces/details/limits
	"spaces": {MaxFile: 5_000_000_000_000},
	// docs.oracle.com/iaas/Content/Object/Tasks/usingmultipartuploads.htm
	"oracle": {MaxFile: 10 << 40},
	// docs.hetzner.com/storage/object-storage/faq/buckets-objects
	"hetzner": {MaxPath: 1024, InBytes: true},
	// yandex.com/support/yandex-360/customers/disk/web/en/uploading: 50 GB.
	// The 1 GB it names for unpaid accounts is the web page's: a free account
	// took a 5 GB file through the API (2027-01-02).
	"yandex": {MaxFile: 50_000_000_000},
}

// planMax keeps what each Box connection's plan takes, for a while: an upload
// asks for every file.
var planMax sync.Map // planKey -> planAnswer

type planKey struct {
	m    *Manager
	org  int64
	name string
}

type planAnswer struct {
	max int64
	at  time.Time
}

// FileLimits tells what connection name accepts of a file and its name.
func (m *Manager) FileLimits(ctx context.Context, name string) (transfer.Limits, error) {
	c, err := m.DB.ConnectionByName(ctx, name)
	if err != nil {
		return transfer.Limits{}, err
	}
	l := kindLimits[c.Kind]
	if s := c.Meta["service"]; s != "" && (c.Kind == S3Keys || c.Kind == WebDAVLogin) {
		l = serviceLimits[s] // Amazon's numbers are not another service's
	}
	if c.Kind == BoxOAuth {
		k := planKey{m, pgstate.OrgOf(ctx), name}
		if v, ok := planMax.Load(k); ok && time.Since(v.(planAnswer).at) < 10*time.Minute {
			l.MaxFile = v.(planAnswer).max
			return l, nil
		}
		pr, _, err := m.OpenAt(ctx, name, "")
		if err != nil {
			return l, err
		}
		if b, ok := pr.(interface {
			MaxUpload(context.Context) (int64, error)
		}); ok {
			if n, err := b.MaxUpload(ctx); err == nil {
				l.MaxFile = n
				planMax.Store(k, planAnswer{n, time.Now()})
			}
		}
	}
	return l, nil
}

// Limits is FileLimits with the room left, when the provider says it. A
// provider that does not answer adds no limit.
func (m *Manager) Limits(ctx context.Context, name string) (transfer.Limits, error) {
	l, err := m.FileLimits(ctx, name)
	if err != nil {
		return l, err
	}
	sp, known, err := m.Space(ctx, name)
	if err != nil && !errors.Is(err, context.Canceled) {
		known = false // the file limits still hold
	}
	if known && sp.Total > 0 {
		l.Free, l.FreeKnown = max(sp.Total-sp.Used, 0), true
	}
	return l, nil
}
