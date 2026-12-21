// @vitest-environment node
import { randomUUID } from 'node:crypto';

import { eq } from 'drizzle-orm';
import { strToU8, zipSync } from 'fflate';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { getTestDB } from '@/database/core/getTestDB';
import { AgentSkillModel } from '@/database/models/agentSkill';
import { globalFiles, users } from '@/database/schemas';
import { Forgejo } from '@/server/modules/Forgejo';
import { GitHub } from '@/server/modules/GitHub';

import { type RepoSkillSource, SkillImporter } from './importer';

vi.mock('@/server/services/file/impls', () => ({
  createFileServiceModule: () => ({ uploadBuffer: vi.fn().mockResolvedValue({ key: 'test' }) }),
}));

const owner = 'owner';
const repo = 'collection';
const host = 'code.example.com';
const commitA = 'a'.repeat(40);
const review = 'skills/team/review';
const sibling = '.agents/skills/other';
const taken = 'skills/team/taken';
const broken = 'skills/broken';
const baseUrl = `https://${host}/${owner}/${repo}`;
const repoUrl = `https://github.com/${owner}/${repo}`;

const doc = (name: string, body = 'Review changes') =>
  strToU8(`---\nname: ${name}\ndescription: Tests\n---\n${body}`);

const zip = Buffer.from(
  zipSync({
    [`${repo}-${commitA}/${review}/SKILL.md`]: doc('review'),
    [`${repo}-${commitA}/${review}/scripts/run.sh`]: strToU8('echo run'),
    [`${repo}-${commitA}/${sibling}/SKILL.md`]: doc('other'),
    [`${repo}-${commitA}/${taken}/SKILL.md`]: doc('taken'),
    [`${repo}-${commitA}/${broken}/SKILL.md`]: strToU8('---\nname: nope\n---'),
  }),
);

const githubSource: RepoSkillSource = {
  branch: 'main',
  commit: commitA,
  owner,
  provider: 'github',
  repo,
};

const forgejoSource: RepoSkillSource = {
  branch: 'main',
  commit: commitA,
  host: 'CODE.EXAMPLE.COM',
  owner,
  provider: 'forgejo',
  repo,
};

const byPath = (candidates: { path: string; status: string }[]) =>
  Object.fromEntries(candidates.map((candidate) => [candidate.path, candidate.status]));

describe('SkillImporter commit-pinned repository scan and import', () => {
  let userId: string;
  let db: Awaited<ReturnType<typeof getTestDB>>;
  let importer: SkillImporter;
  let model: AgentSkillModel;
  const extraUserIds: string[] = [];

  beforeEach(async () => {
    userId = randomUUID();
    db = await getTestDB();
    await db.insert(users).values({ id: userId });
    importer = new SkillImporter(db, userId);
    model = new AgentSkillModel(db, userId);
  });

  afterEach(async () => {
    vi.restoreAllMocks();
    for (const id of [userId, ...extraUserIds]) {
      await db.delete(users).where(eq(users.id, id));
      await db.delete(globalFiles).where(eq(globalFiles.creator, id));
    }
    extraUserIds.length = 0;
  });

  it('scans a whole GitHub repository at a pinned commit with the manual classification', async () => {
    const download = vi.spyOn(GitHub.prototype, 'downloadCommitZip').mockResolvedValue(zip);
    const resolveCommit = vi.spyOn(GitHub.prototype, 'resolveCommit').mockResolvedValue(commitA);
    const resolveDefaultBranch = vi
      .spyOn(GitHub.prototype, 'resolveDefaultBranch')
      .mockResolvedValue('main');
    await model.create({
      content: 'Existing',
      description: 'Taken',
      identifier: 'user.taken',
      manifest: { description: 'Taken', name: 'taken' },
      name: 'taken',
      source: 'user',
    });

    const manual = await importer.discoverGitHubSkills(repoUrl);
    expect(byPath(manual.candidates)).toEqual({
      [sibling]: 'new',
      [broken]: 'invalid',
      [review]: 'new',
      [taken]: 'conflict',
    });

    download.mockClear();
    resolveCommit.mockClear();
    resolveDefaultBranch.mockClear();

    const scan = await importer.discoverRepoSkillsAtCommit({
      ...githubSource,
      branch: 'release',
    });

    expect(scan.commit).toBe(commitA);
    expect(scan.scope).toMatch(/^[a-f0-9]{64}$/);
    expect(scan.candidates).toEqual(manual.candidates);
    expect(download).toHaveBeenCalledTimes(1);
    expect(download).toHaveBeenCalledWith({ branch: 'release', owner, repo }, commitA);
    expect(resolveCommit).not.toHaveBeenCalled();
    expect(resolveDefaultBranch).not.toHaveBeenCalled();
  });

  it('scans a Forgejo repository at a pinned commit through its lowercased host', async () => {
    const download = vi.spyOn(Forgejo.prototype, 'downloadCommitZip').mockResolvedValue(zip);
    const resolveCommit = vi.spyOn(Forgejo.prototype, 'resolveCommit').mockResolvedValue(commitA);
    const resolveDefaultBranch = vi
      .spyOn(Forgejo.prototype, 'resolveDefaultBranch')
      .mockResolvedValue('main');
    await model.create({
      content: 'Existing',
      description: 'Taken',
      identifier: 'user.taken',
      manifest: { description: 'Taken', name: 'taken' },
      name: 'taken',
      source: 'user',
    });

    const scan = await importer.discoverRepoSkillsAtCommit(forgejoSource);

    expect(scan.commit).toBe(commitA);
    expect(byPath(scan.candidates)).toEqual({
      [sibling]: 'new',
      [broken]: 'invalid',
      [review]: 'new',
      [taken]: 'conflict',
    });
    expect(download).toHaveBeenCalledTimes(1);
    expect(download).toHaveBeenCalledWith(
      { branch: 'main', host, owner, provider: 'forgejo', repo },
      commitA,
    );
    expect(resolveCommit).not.toHaveBeenCalled();
    expect(resolveDefaultBranch).not.toHaveBeenCalled();
  });

  it('refuses a Forgejo source without a host before downloading anything', async () => {
    const download = vi.spyOn(Forgejo.prototype, 'downloadCommitZip').mockResolvedValue(zip);

    await expect(
      importer.discoverRepoSkillsAtCommit({
        branch: 'main',
        commit: commitA,
        owner,
        provider: 'forgejo',
        repo,
      }),
    ).rejects.toMatchObject({ code: 'INVALID_URL', name: 'SkillImportError' });
    expect(download).not.toHaveBeenCalled();
  });

  it('imports chosen GitHub paths at the pinned commit once and is idempotent', async () => {
    const download = vi.spyOn(GitHub.prototype, 'downloadCommitZip').mockResolvedValue(zip);
    const resolveCommit = vi.spyOn(GitHub.prototype, 'resolveCommit');
    const resolveDefaultBranch = vi.spyOn(GitHub.prototype, 'resolveDefaultBranch');

    await importer.discoverRepoSkillsAtCommit(githubSource);
    download.mockClear();

    const outcomes = await importer.importRepoSkillsAtCommit(githubSource, [review, sibling]);

    expect(outcomes).toEqual([
      { path: review, skillId: expect.any(String), status: 'created' },
      { path: sibling, skillId: expect.any(String), status: 'created' },
    ]);
    expect(download).toHaveBeenCalledTimes(1);
    expect(download).toHaveBeenCalledWith({ branch: 'main', owner, repo }, commitA);
    expect(resolveCommit).not.toHaveBeenCalled();
    expect(resolveDefaultBranch).not.toHaveBeenCalled();

    const reviewSkill = (await model.findByName('review'))!;
    const siblingSkill = (await model.findByName('other'))!;
    expect(reviewSkill.id).toBe(outcomes[0].skillId);
    expect(siblingSkill.id).toBe(outcomes[1].skillId);
    expect(reviewSkill.source).toBe('market');
    expect(reviewSkill.upstream).toEqual({
      installedCommit: commitA,
      installedFingerprint: expect.any(String),
      owner,
      path: review,
      ref: 'main',
      repo,
    });
    expect(reviewSkill.identifier).toMatch(/^owner-collection-review-[a-f0-9]{20}$/);
    expect(reviewSkill.manifest.sourceUrl).toBe(`${repoUrl}/tree/${commitA}/${review}`);
    expect(reviewSkill.manifest.repository).toBe(repoUrl);
    expect(reviewSkill.resources?.['scripts/run.sh']).toBeDefined();
    expect(reviewSkill.zipFileHash).toBeDefined();

    download.mockClear();
    const second = await importer.importRepoSkillsAtCommit(githubSource, [review, sibling]);

    expect(second).toEqual([
      { path: review, skillId: reviewSkill.id, status: 'unchanged' },
      { path: sibling, skillId: siblingSkill.id, status: 'unchanged' },
    ]);
    expect(download).toHaveBeenCalledTimes(1);
    expect((await model.findAll()).total).toBe(2);
  });

  it('creates the same upstream, identifier, manifest and content as the manual GitHub import', async () => {
    const download = vi.spyOn(GitHub.prototype, 'downloadCommitZip').mockResolvedValue(zip);
    vi.spyOn(GitHub.prototype, 'resolveCommit').mockResolvedValue(commitA);
    vi.spyOn(GitHub.prototype, 'resolveDefaultBranch').mockResolvedValue('main');

    const outcome = await importer.importRepoSkillsAtCommit(githubSource, [review]);
    expect(outcome).toEqual([{ path: review, skillId: expect.any(String), status: 'created' }]);
    expect(download).toHaveBeenCalledTimes(1);

    const manualUserId = randomUUID();
    extraUserIds.push(manualUserId);
    await db.insert(users).values({ id: manualUserId });
    const manualImporter = new SkillImporter(db, manualUserId);
    const manualModel = new AgentSkillModel(db, manualUserId);
    const manualScan = await manualImporter.discoverGitHubSkills(repoUrl);
    const manualOutcome = await manualImporter.importGitHubSkills({
      ...manualScan,
      gitUrl: repoUrl,
      selections: [{ path: review, revision: null }],
    });
    expect(manualOutcome).toEqual([{ path: review, status: 'created' }]);

    const created = (await model.findByName('review'))!;
    const manual = (await manualModel.findByName('review'))!;
    expect(created.identifier).toBe(manual.identifier);
    expect(created.upstream).toEqual(manual.upstream);
    expect(created.manifest.sourceUrl).toBe(manual.manifest.sourceUrl);
    expect(created.manifest.repository).toBe(manual.manifest.repository);
    expect(created.content).toBe(manual.content);
    expect(created.resources).toEqual(manual.resources);
    expect(created.zipFileHash).toBe(manual.zipFileHash);
  });

  it('imports a Forgejo path with host-scoped upstream, identifier and sourceUrl', async () => {
    const download = vi.spyOn(Forgejo.prototype, 'downloadCommitZip').mockResolvedValue(zip);
    const resolveCommit = vi.spyOn(Forgejo.prototype, 'resolveCommit');
    const resolveDefaultBranch = vi.spyOn(Forgejo.prototype, 'resolveDefaultBranch');

    const outcomes = await importer.importRepoSkillsAtCommit(forgejoSource, [review]);

    expect(outcomes).toEqual([{ path: review, skillId: expect.any(String), status: 'created' }]);
    expect(download).toHaveBeenCalledTimes(1);
    expect(download).toHaveBeenCalledWith(
      { branch: 'main', host, owner, provider: 'forgejo', repo },
      commitA,
    );
    expect(resolveCommit).not.toHaveBeenCalled();
    expect(resolveDefaultBranch).not.toHaveBeenCalled();

    const skill = (await model.findByName('review'))!;
    expect(skill.upstream).toEqual({
      host,
      installedCommit: commitA,
      installedFingerprint: expect.any(String),
      owner,
      path: review,
      provider: 'forgejo',
      ref: 'main',
      repo,
    });
    expect(skill.identifier).toMatch(
      /^forgejo-code-example-com-owner-collection-review-[a-f0-9]{20}$/,
    );
    expect(skill.manifest.sourceUrl).toBe(`${baseUrl}/src/commit/${commitA}/${review}`);
    expect(skill.manifest.repository).toBe(baseUrl);
    expect(await importer.importRepoSkillsAtCommit(forgejoSource, [review])).toEqual([
      { path: review, skillId: skill.id, status: 'unchanged' },
    ]);
  });

  it('returns conflict and failed outcomes per path while another path is created', async () => {
    const download = vi.spyOn(GitHub.prototype, 'downloadCommitZip').mockResolvedValue(zip);
    const existing = await model.create({
      content: 'Existing content',
      description: 'Taken',
      identifier: 'user.taken',
      manifest: { description: 'Taken', name: 'taken' },
      name: 'taken',
      source: 'user',
    });

    const outcomes = await importer.importRepoSkillsAtCommit(githubSource, [
      taken,
      broken,
      review,
      'skills/missing',
    ]);

    expect(download).toHaveBeenCalledTimes(1);
    expect(outcomes).toHaveLength(4);
    expect(outcomes[0]).toEqual({
      error: 'Skill name already in use',
      path: taken,
      status: 'conflict',
    });
    expect(outcomes[1]).toMatchObject({
      path: broken,
      status: 'failed',
    });
    expect(outcomes[1].error).toContain('Invalid skill manifest');
    expect(outcomes[2]).toEqual({
      path: review,
      skillId: expect.any(String),
      status: 'created',
    });
    expect(outcomes[3]).toEqual({
      error: 'Skill outside selected scope',
      path: 'skills/missing',
      status: 'failed',
    });

    const stored = (await model.findById(existing.id))!;
    expect(stored.content).toBe('Existing content');
    expect(stored.name).toBe('taken');
    expect((await model.findAll()).total).toBe(2);
  });

  it('resolves a GitHub branch head through the provider reader without reading an archive', async () => {
    const head = 'b'.repeat(40);
    const resolveCommit = vi.spyOn(GitHub.prototype, 'resolveCommit').mockResolvedValue(head);
    const download = vi.spyOn(GitHub.prototype, 'downloadCommitZip');
    const resolveDefaultBranch = vi.spyOn(GitHub.prototype, 'resolveDefaultBranch');

    await expect(
      importer.resolveBranchHead({
        branch: 'release',
        owner,
        provider: 'github',
        repo,
      }),
    ).resolves.toBe(head);

    expect(resolveCommit).toHaveBeenCalledTimes(1);
    expect(resolveCommit).toHaveBeenCalledWith({ branch: 'release', owner, repo });
    expect(download).not.toHaveBeenCalled();
    expect(resolveDefaultBranch).not.toHaveBeenCalled();
  });

  it('resolves a Forgejo branch head through its lowercased host without reading an archive', async () => {
    const head = 'c'.repeat(40);
    const resolveCommit = vi.spyOn(Forgejo.prototype, 'resolveCommit').mockResolvedValue(head);
    const download = vi.spyOn(Forgejo.prototype, 'downloadCommitZip');
    const resolveDefaultBranch = vi.spyOn(Forgejo.prototype, 'resolveDefaultBranch');

    await expect(
      importer.resolveBranchHead({
        branch: 'release',
        host: 'CODE.EXAMPLE.COM',
        owner,
        provider: 'forgejo',
        repo,
      }),
    ).resolves.toBe(head);

    expect(resolveCommit).toHaveBeenCalledTimes(1);
    expect(resolveCommit).toHaveBeenCalledWith({
      branch: 'release',
      host,
      owner,
      provider: 'forgejo',
      repo,
    });
    expect(download).not.toHaveBeenCalled();
    expect(resolveDefaultBranch).not.toHaveBeenCalled();
  });

  it('refuses a Forgejo branch source without a host before reading anything', async () => {
    const resolveCommit = vi.spyOn(Forgejo.prototype, 'resolveCommit');
    const download = vi.spyOn(Forgejo.prototype, 'downloadCommitZip');

    await expect(
      importer.resolveBranchHead({
        branch: 'main',
        owner,
        provider: 'forgejo',
        repo,
      }),
    ).rejects.toMatchObject({ code: 'INVALID_URL', name: 'SkillImportError' });
    expect(resolveCommit).not.toHaveBeenCalled();
    expect(download).not.toHaveBeenCalled();
  });
});
