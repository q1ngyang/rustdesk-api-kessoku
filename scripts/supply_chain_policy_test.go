package scripts

import (
	"bufio"
	"os"
	"regexp"
	"strings"
	"testing"
)

var immutableAction = regexp.MustCompile(`^\s*(?:-\s*)?uses:\s+[^@\s]+@[0-9a-f]{40}(?:\s+#.*)?$`)

func TestWorkflowActionsUseImmutableCommits(t *testing.T) {
	for _, path := range []string{".github/workflows/ci.yml", ".github/workflows/build.yml", ".github/workflows/release.yml"} {
		file, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		scanner := bufio.NewScanner(file)
		lineNumber := 0
		for scanner.Scan() {
			lineNumber++
			line := scanner.Text()
			if strings.Contains(line, "uses:") && !immutableAction.MatchString(line) {
				_ = file.Close()
				t.Fatalf("%s:%d action is not pinned to a full commit: %s", path, lineNumber, line)
			}
		}
		if err := scanner.Err(); err != nil {
			_ = file.Close()
			t.Fatal(err)
		}
		if err := file.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCandidateWorkflowCannotPublishOrDownloadUnverifiedToolchains(t *testing.T) {
	contents, err := os.ReadFile(".github/workflows/build.yml")
	if err != nil {
		t.Fatal(err)
	}
	workflow := string(contents)
	for _, forbidden := range []string{
		"push: true",
		"packages: write",
		"contents: write",
		"action-gh-release",
		"docker/login-action",
		"changelogithub",
		"musl.ljw.red",
		"wget ",
	} {
		if strings.Contains(workflow, forbidden) {
			t.Fatalf("candidate workflow contains publishing or unverified input %q", forbidden)
		}
	}
	if !strings.Contains(workflow, "permissions:\n  contents: read") {
		t.Fatal("candidate workflow is not explicitly read-only")
	}
	if strings.Contains(workflow, "\n  push:\n") {
		t.Fatal("candidate workflow must require an explicit non-publishing dispatch")
	}
}

func TestSecurityToolDownloadsHaveFixedVersionsAndChecksums(t *testing.T) {
	contents, err := os.ReadFile("scripts/install-ci-tools.sh")
	if err != nil {
		t.Fatal(err)
	}
	script := string(contents)
	for _, required := range []string{
		"actionlint_version=1.7.12",
		"actionlint_sha256=8aca8db96f1b94770f1b0d72b6dddcb1ebb8123cb3712530b08cc387b349a3d8",
		"gitleaks_version=8.25.1",
		"gitleaks_sha256=3000d057342489827ee127310771873000b658f2987be7bbd21968ab7443913a",
		"syft_version=1.50.0",
		"syft_sha256=bf7b29ff57f06da30918266a0e1c2885a8f99784798d1bdb1628886aa015d788",
		"sha256sum --check --status",
	} {
		if !strings.Contains(script, required) {
			t.Fatalf("CI tool installer is missing pinned evidence %q", required)
		}
	}
}

func TestLocalReleaseDrillsPinArtifactsAndRespectTMPDIR(t *testing.T) {
	files := map[string][]string{
		"scripts/verify-official-starry-client-matrix.sh": {
			"STARRY_MATRIX_INDEX_DIGEST",
			"STARRY_MATRIX_REVISION",
			"STARRY_MATRIX_HBBS_SHA256",
			"STARRY_MATRIX_HBBR_SHA256",
			"STARRY_MATRIX_AGENT_SHA256",
			"starry_revision=${STARRY_MATRIX_REVISION:-bc17da50fead2519c4859e7f483d8a1773821d44}",
			"host_tmp_root=${TMPDIR:-/var/tmp/codex-q1ngyang}",
			"bootstrap_hbbs_name=\"matrix-key-bootstrap-${matrix_id}\"",
			"-e RUSTDESK_API_RUSTDESK_KEY=\"$matrix_server_key\"",
			"matrix login failed: HTTP %s error=%s",
		},
		"scripts/verify-local-admin-candidate.sh": {
			"local_deb_version=\"${release_version}~local.1-1\"",
			"host_tmp_root=${TMPDIR:-/var/tmp/codex-q1ngyang}",
			"-e EXPECTED_DEB_VERSION=\"$local_deb_version\"",
			"smoke_rustdesk_public_key='AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8='",
			"-e RUSTDESK_API_RUSTDESK_KEY=\"$smoke_rustdesk_public_key\"",
			"docker container inspect --format '{{.State.Running}}'",
			"local candidate HTTP port was not published",
		},
	}
	for path, required := range files {
		contents, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		script := string(contents)
		for _, value := range required {
			if !strings.Contains(script, value) {
				t.Fatalf("%s is missing release-drill invariant %q", path, value)
			}
		}
		if strings.Contains(script, "mktemp -d /tmp/") {
			t.Fatalf("%s creates host build state under /tmp", path)
		}
	}
	if contents, err := os.ReadFile("scripts/verify-local-admin-candidate.sh"); err != nil {
		t.Fatal(err)
	} else {
		script := string(contents)
		if strings.Contains(script, "2.8.3~local.1-1") {
			t.Fatal("local candidate drill still hard-codes a legacy DEB version")
		}
		if strings.Contains(script, `docker run --rm -d --name "$container_name"`) {
			t.Fatal("local candidate removes a failed HTTP container before diagnostics can inspect it")
		}
	}
}

func TestWorkflowsRunPinnedActionlint(t *testing.T) {
	for _, path := range []string{".github/workflows/ci.yml", ".github/workflows/build.yml"} {
		contents, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(contents), `kessoku-tools/actionlint`) {
			t.Fatalf("%s does not run the checksum-pinned workflow linter", path)
		}
	}
}

func TestPublicationConsumesExactApprovedCandidateAndAttestsIt(t *testing.T) {
	legacyModulePath := "github.com/q1ngyang/rustdesk-api-kessoku/" + "v2"
	contents, err := os.ReadFile(".github/workflows/release.yml")
	if err != nil {
		t.Fatal(err)
	}
	workflow := string(contents)
	for _, required := range []string{
		`test "$status" = APPROVED`,
		`id: guard`,
		`test "$release_tag" = "${GITHUB_REF_NAME}"`,
		`if [ "${GITHUB_REF_TYPE}" = tag ]; then`,
		`test "${GITHUB_REF_TYPE}" = branch`,
		`test "${GITHUB_REF_NAME}" = master`,
		`.head_branch)" = master`,
		`if: inputs.mode == 'prepare'`,
		`if: inputs.mode == 'publish'`,
		`verify_remote_annotated_tag`,
		`git merge-base --is-ancestor "$candidate_sha" "$GITHUB_SHA"`,
		`.github/workflows/release.yml |`,
		`docs/releases/RELEASE-CHECKLIST.md |`,
		`docs/releases/RELEASE-PROCESS.md |`,
		`scripts/supply_chain_policy_test.go)`,
		`source_sha=%s\n`,
		`candidate-${{ steps.guard.outputs.source_sha }}`,
		`PUSHED_DIGEST: ${{ steps.candidate-image.outputs.digest }}`,
		`test "$registry_digest" = "$PUSHED_DIGEST"`,
		`docker buildx imagetools create`,
		`test "$version_digest" = "$candidate_digest"`,
		`test "$stable_digest" = "$candidate_digest"`,
		`repos/${GITHUB_REPOSITORY}/git/tags`,
		`refs/tags/${release_tag}`,
		`exact annotated tag already exists`,
		`gh release create "$RELEASE_TAG" --draft --verify-tag`,
		`gh release upload "$RELEASE_TAG" candidate/release-assets/* --clobber`,
		`gh release edit "$RELEASE_TAG" --draft=false --latest`,
		`gh release download "$RELEASE_TAG" --dir "$downloaded_assets"`,
		`diff -u "$expected_assets" "$actual_assets"`,
		`(cd "$downloaded_assets" && sha256sum --check SHA256SUMS)`,
		`kessoku-release-candidate-${{ steps.guard.outputs.source_sha }}`,
		`actions/attest-build-provenance@96278af6caaf10aea03fd8d33a09a777ca52d62f`,
		`actions/attest-sbom@4651f806c01d8637787e274ac3bdf724ef169f34`,
		`subject-checksums: candidate/release-assets/SHA256SUMS`,
		`artifact-metadata: write`,
		`context: candidate/docker`,
		`version: v0.36.1`,
		`driver-opts: image=moby/buildkit@sha256:28a898719c18a33f4e8000685287fa36fd0dd9560c6440227d3a732d79bb41d8`,
		`provenance: mode=max`,
		`sbom: true`,
		`candidate/release-assets/GO-BUILD-INFO.txt`,
		`candidate/release-assets/VERSION.json`,
		`github.com/q1ngyang/rustdesk-api-kessoku/v3/cmd`,
		`chmod 0755 candidate/docker/release/kessoku-api`,
		`cmp "$archive_binary" candidate/docker/release/kessoku-api`,
		`vcs.revision='"${SOURCE_SHA}"`,
		`vcs.modified=false`,
		`--target "$SOURCE_SHA"`,
		`test "$(wc -l < release-notes.md)" -le 12`,
	} {
		if !strings.Contains(workflow, required) {
			t.Fatalf("publication workflow is missing fail-closed control %q", required)
		}
	}
	if !strings.Contains(workflow, "environment: kessoku-release") {
		t.Fatal("publication workflow does not require the release environment")
	}
	if strings.Contains(workflow, `git cat-file -t "refs/tags/${release_tag}"`) {
		t.Fatal("publication workflow trusts checkout's local tag representation instead of the remote annotated tag")
	}
	if strings.Contains(workflow, legacyModulePath) {
		t.Fatal("publication workflow still validates a project-owned /v2 module path")
	}
	buildContents, err := os.ReadFile(".github/workflows/build.yml")
	if err != nil {
		t.Fatal(err)
	}
	buildWorkflow := string(buildContents)
	for _, required := range []string{
		`release_tag:`,
		`test "${GITHUB_REF_TYPE}" = branch`,
		`test "${GITHUB_REF_NAME}" = master`,
		`test "$release_tag" = "$REQUESTED_RELEASE_TAG"`,
		`git ls-remote --exit-code origin "refs/tags/${release_tag}"`,
		`scripts/verify-generated-api-docs.sh`,
		`github.com/q1ngyang/rustdesk-api-kessoku/v3/cmd`,
	} {
		if !strings.Contains(buildWorkflow, required) {
			t.Fatalf("candidate workflow is missing pre-tag control %q", required)
		}
	}
	if strings.Contains(buildWorkflow, `test "$release_tag" = v3.0.`) ||
		strings.Contains(buildWorkflow, legacyModulePath) {
		t.Fatal("candidate workflow hard-codes a release or validates a legacy module path")
	}
	ciContents, err := os.ReadFile(".github/workflows/ci.yml")
	if err != nil {
		t.Fatal(err)
	}
	ciWorkflow := string(ciContents)
	for _, required := range []string{
		`scripts/verify-generated-api-docs.sh`,
		`python3 scripts/check_release_identity.py`,
		`python3 scripts/check_action_pins.py`,
	} {
		if !strings.Contains(ciWorkflow, required) {
			t.Fatalf("pre-merge CI is missing release preflight %q", required)
		}
	}
	if !strings.Contains(buildWorkflow, `python3 scripts/check_action_pins.py`) {
		t.Fatal("candidate workflow does not verify immutable action pins")
	}
	signIndex := strings.Index(workflow, "Sign build provenance for every candidate subject")
	loginIndex := strings.Index(workflow, "docker/login-action@")
	imageIndex := strings.Index(workflow, "Build and push commit-addressed candidate image before tagging")
	imageVerifyIndex := strings.Index(workflow, "Verify the pushed candidate image before tagging")
	notesIndex := strings.Index(workflow, "Prepare concise release notes")
	tagIndex := strings.Index(workflow, "Create immutable tag after every pre-publication gate")
	if signIndex < 0 || loginIndex < 0 || imageIndex < 0 || imageVerifyIndex < 0 ||
		notesIndex < 0 || tagIndex < 0 ||
		!(signIndex < tagIndex && loginIndex < tagIndex && imageIndex < imageVerifyIndex &&
			imageVerifyIndex < tagIndex && notesIndex < tagIndex) {
		t.Fatal("immutable tag creation must follow signing, registry, image, and release-note preflights")
	}
	status, err := os.ReadFile("docs/releases/RELEASE_STATUS")
	if err != nil {
		t.Fatal(err)
	}
	statusText := string(status)
	releaseTag := regexp.MustCompile(`(?m)^release_tag: (v[0-9]+\.[0-9]+\.[0-9]+(?:[.-][A-Za-z0-9.]+)?)$`).FindStringSubmatch(statusText)
	statuses := regexp.MustCompile("(?m)^status: (.*)$").FindAllStringSubmatch(statusText, -1)
	if len(statuses) != 1 || len(releaseTag) != 2 {
		t.Fatal("candidate requires a single status and immutable tag")
	}
	switch statuses[0][1] {
	case "DEVELOPMENT":
		// A development source must fail both protected workflow entry points.
		for _, path := range []string{".github/workflows/build.yml", ".github/workflows/release.yml"} {
			contents, err := os.ReadFile(path)
			if err != nil || !regexp.MustCompile(`(?m)^\s*test "\$status" = APPROVED\s*$`).Match(contents) || strings.Contains(string(contents), "DEVELOPMENT") {
				t.Fatalf("%s must reject unapproved candidates", path)
			}
		}
	case "APPROVED":
	default:
		t.Fatal("unexpected release status")
	}
	versionContents, err := os.ReadFile("resources/version")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(versionContents)) != releaseTag[1] {
		t.Fatal("runtime version must match the approved release tag")
	}
}

func TestCompilerFrontendAndVulnerabilityScannerArePinned(t *testing.T) {
	files := map[string][]string{
		"go.mod": {
			"go 1.26",
			"toolchain go1.26.12",
		},
		"examples/dev/Dockerfile": {
			"golang:1.26.12-bookworm@sha256:3b99e9aac875be108f84977411858dff8155b1ee26f154a4c025139f7b3353ff",
			"node:24.15.0-bookworm@sha256:f22d6a1f082c02f292e86929b5b0442ac2e5eaf438a5dea9b1566601c3e05940",
			`test "$(npm --version)" = "11.12.1"`,
		},
		".github/workflows/ci.yml": {
			"govulncheck@v1.7.0",
			"go1.26.12",
			"shell: bash",
		},
		".github/workflows/build.yml": {
			"GO_VERSION: 1.26.12",
			"NODE_VERSION: 24.15.0",
			"NPM_VERSION: 11.12.1",
			"shell: bash",
			`test "$GITHUB_WORKSPACE" = "$PWD"`,
			`git config --global --add safe.directory "$GITHUB_WORKSPACE"`,
			`printf '%s\n' "$mod_before" "$sum_before" | sha256sum --check`,
			`env -u KESSOKU_TEST_POSTGRES_DSN -u KESSOKU_TEST_MYSQL_DSN`,
			"chmod 0755 runtime/release/kessoku-api",
			`grep -Eq '^-rwxr-xr-x '`,
			"npm sbom --omit=dev --sbom-format cyclonedx",
			"npm audit signatures",
			`diff -u "${RUNNER_TEMP}/admin-web-dist-1.sha256"`,
			"cache-dependency-path: |",
			"frontend/web-client/package-lock.json",
			`diff -u "${RUNNER_TEMP}/web-client-dist-1.sha256"`,
			"kessoku-web-client.cdx.json",
		},
	}
	for path, requiredValues := range files {
		contents, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, required := range requiredValues {
			if !strings.Contains(string(contents), required) {
				t.Fatalf("%s is missing pinned input %q", path, required)
			}
		}
	}
}

func TestAdminWebIsEmbeddedWithReviewedProvenance(t *testing.T) {
	const importCommit = "2a9d037fc271cf96b39fd4add4b97c4ff4477f12"
	const seedCommit = "3998c2a9213fcd047252776d0f0db33e6717026c"
	for _, path := range []string{"docs/development/ADMIN-WEB-PROVENANCE.md", "frontend/admin-web/PROVENANCE.md"} {
		contents, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		text := string(contents)
		for _, commit := range []string{importCommit, seedCommit} {
			if !strings.Contains(text, commit) {
				t.Fatalf("%s does not record admin-web lineage %s", path, commit)
			}
		}
	}
	for _, path := range []string{".github/workflows/build.yml", "examples/dev/Dockerfile"} {
		contents, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		text := string(contents)
		if !strings.Contains(text, "frontend/admin-web/") {
			t.Fatalf("%s does not build the embedded admin-web source", path)
		}
		for _, forbidden := range []string{"rustdesk-api-kessoku-web", "git fetch", "lejianwen/rustdesk-api-web@master"} {
			if strings.Contains(text, forbidden) {
				t.Fatalf("%s accepts external or moving admin-web input %q", path, forbidden)
			}
		}
	}
}

func TestLocalCandidateVerifierCannotPublishOrSubstituteFrontendSource(t *testing.T) {
	contents, err := os.ReadFile("scripts/verify-local-admin-candidate.sh")
	if err != nil {
		t.Fatal(err)
	}
	script := string(contents)
	for _, required := range []string{
		`admin_web_root="$repo_root/frontend/admin-web"`,
		`web_client_root="$repo_root/frontend/web-client"`,
		"admin_import_commit=2a9d037fc271cf96b39fd4add4b97c4ff4477f12",
		"admin_seed_commit=3998c2a9213fcd047252776d0f0db33e6717026c",
		"npm ci",
		"npm audit signatures",
		"vcs.modified=false",
		"frame-ancestors 'none'",
		"WEB-CLIENT-DIST-SHA256SUMS",
		"kessoku-web-client.cdx.json",
		`web_client_source/LICENSE`,
		`web_client_source/NOTICE.md`,
		`third-party-licenses/@bufbuild-protobuf-2.9.0.txt`,
		`config.docker-builtin.yaml`,
	} {
		if !strings.Contains(script, required) {
			t.Fatalf("local candidate verifier is missing %q", required)
		}
	}
	for _, forbidden := range []string{"git push", "docker push", "gh release", "npm publish"} {
		if strings.Contains(script, forbidden) {
			t.Fatalf("local candidate verifier contains publishing command %q", forbidden)
		}
	}
}

func TestWebClientThirdPartyLicenceTextIsRequiredInEveryArtifact(t *testing.T) {
	const licencePath = "third-party-licenses/@bufbuild-protobuf-2.9.0.txt"
	for _, path := range []string{
		"Dockerfile",
		"examples/dev/Dockerfile",
		"scripts/build/build.sh",
		"scripts/build/build.bat",
		"scripts/build/build-deb.sh",
		"scripts/build/copy-runtime-resources.sh",
		"scripts/verify-local-admin-candidate.sh",
		".github/workflows/ci.yml",
		".github/workflows/build.yml",
		".github/workflows/release.yml",
	} {
		contents, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		text := strings.ReplaceAll(string(contents), `\`, "/")
		if !strings.Contains(text, licencePath) {
			t.Fatalf("%s does not require the Web Client runtime licence text", path)
		}
	}
}

func TestReleaseBuildsCompileTheModulePackageWithVCSEvidence(t *testing.T) {
	files := map[string][]string{
		"scripts/build/build.sh": {
			"-buildvcs=true -ldflags \"${KESSOKU_BUILD_LDFLAGS}\" -o release/kessoku-api ./cmd",
			"internal/buildinfo.Version=${KESSOKU_RELEASE_VERSION}",
			"internal/buildinfo.GitCommit=${KESSOKU_SOURCE_COMMIT}",
			"internal/buildinfo.BuildTime=${KESSOKU_BUILD_TIME}",
			"VERSION.json",
			"GO-BUILD-INFO.txt",
			"vcs.revision=${KESSOKU_SOURCE_COMMIT}",
			"vcs.modified=false",
		},
		"scripts/build/build.bat": {
			"-buildvcs=true -ldflags \"-X github.com/q1ngyang/rustdesk-api-kessoku/v3/internal/buildinfo.Version=",
			"internal/buildinfo.GitCommit=%KESSOKU_SOURCE_COMMIT%",
			"internal/buildinfo.BuildTime=%KESSOKU_BUILD_TIME%",
			"VERSION.json",
			"GO-BUILD-INFO.txt",
			"vcs.revision=%KESSOKU_SOURCE_COMMIT%",
			"vcs.modified=false",
		},
		".github/workflows/build.yml": {
			`test -z "$(git status --porcelain --untracked-files=all)"`,
			`-o "$binary_stage/kessoku-api" ./cmd`,
			`-o "$binary_stage/kessoku-api.rebuild" ./cmd`,
			`cmp "$binary_stage/kessoku-api"`,
			"GO-BUILD-INFO.txt",
			"VERSION.json",
			"runtime/GO-BUILD-INFO.txt",
			"runtime/VERSION.json",
			"internal/buildinfo.Version=${build_version}",
			"internal/buildinfo.GitCommit=${GITHUB_SHA}",
			"internal/buildinfo.BuildTime=${build_time}",
			`vcs.revision='"${GITHUB_SHA}"`,
			"vcs.modified=false",
		},
	}
	for path, requiredValues := range files {
		contents, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		text := string(contents)
		for _, required := range requiredValues {
			if !strings.Contains(text, required) {
				t.Fatalf("%s does not preserve VCS evidence control %q", path, required)
			}
		}
	}

	contents, err := os.ReadFile("examples/dev/Dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	developmentBuild := string(contents)
	for _, required := range []string{
		"development-only source build intentionally receives no .git directory",
		"-buildvcs=false",
		"-o /out/kessoku-api ./cmd",
	} {
		if !strings.Contains(developmentBuild, required) {
			t.Fatalf("examples/dev/Dockerfile is missing explicit non-release build control %q", required)
		}
	}
	if strings.Contains(developmentBuild, "-buildvcs=true") {
		t.Fatal("examples/dev/Dockerfile cannot claim VCS evidence when .git is excluded")
	}
}

func TestEmbeddedFrontendDerivativesCannotDirtyBackendVCSEvidence(t *testing.T) {
	ignoreContents, err := os.ReadFile(".gitignore")
	if err != nil {
		t.Fatal(err)
	}
	ignore := string(ignoreContents)
	for _, required := range []string{"resources/admin", "resources/client", "frontend/web-client/node_modules", "frontend/web-client/dist"} {
		if !strings.Contains(ignore, required) {
			t.Fatalf("candidate-generated frontend path is not ignored: %s", required)
		}
	}

	workflowContents, err := os.ReadFile(".github/workflows/build.yml")
	if err != nil {
		t.Fatal(err)
	}
	workflow := string(workflowContents)
	if strings.Contains(workflow, "--if-present") {
		t.Fatal("candidate frontend gates must not be optional")
	}
	for _, required := range []string{
		"working-directory: frontend/admin-web",
		"mkdir -p ../../resources/admin",
		"mkdir -p ../../resources/client",
		`test -z "$(git status --porcelain --untracked-files=all)"`,
	} {
		if !strings.Contains(workflow, required) {
			t.Fatalf("candidate frontend/VCS isolation is missing %q", required)
		}
	}

	dockerIgnoreContents, err := os.ReadFile(".dockerignore")
	if err != nil {
		t.Fatal(err)
	}
	dockerIgnore := string(dockerIgnoreContents)
	if !strings.Contains(dockerIgnore, ".git/") {
		t.Fatal("development Docker context must exclude Git metadata")
	}
	for _, required := range []string{"frontend/admin-web/node_modules/", "frontend/admin-web/dist/", "frontend/web-client/node_modules/", "frontend/web-client/dist/"} {
		if !strings.Contains(dockerIgnore, required) {
			t.Fatalf("development Docker context does not exclude derivative %s", required)
		}
	}
}

func TestWorkflowContainerImagesUseImmutableDigests(t *testing.T) {
	for _, path := range []string{".github/workflows/ci.yml", ".github/workflows/build.yml", ".github/workflows/release.yml"} {
		contents, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		scanner := bufio.NewScanner(strings.NewReader(string(contents)))
		lineNumber := 0
		for scanner.Scan() {
			lineNumber++
			line := strings.TrimSpace(scanner.Text())
			if strings.HasPrefix(line, "image:") && !strings.Contains(line, "@sha256:") {
				t.Fatalf("%s:%d workflow image is not digest-pinned: %s", path, lineNumber, line)
			}
		}
		if err := scanner.Err(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDockerBaseImagesUseImmutableDigests(t *testing.T) {
	for _, path := range []string{"Dockerfile", "examples/dev/Dockerfile"} {
		contents, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		scanner := bufio.NewScanner(strings.NewReader(string(contents)))
		lineNumber := 0
		for scanner.Scan() {
			lineNumber++
			line := strings.TrimSpace(scanner.Text())
			if strings.HasPrefix(line, "FROM ") && !strings.Contains(line, "@sha256:") {
				t.Fatalf("%s:%d base image is not digest-pinned: %s", path, lineNumber, line)
			}
		}
		if err := scanner.Err(); err != nil {
			t.Fatal(err)
		}
	}
}
