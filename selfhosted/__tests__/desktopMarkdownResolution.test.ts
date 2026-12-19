// @vitest-environment node
import { spawnSync } from 'node:child_process';
import { mkdtemp, readFile, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

import { describe, expect, it } from 'vitest';
import { parse as parseYaml, stringify as stringifyYaml } from 'yaml';

const REPO_ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..');

const PROBE_SCRIPT = `
import { unified } from 'unified';
import remarkCjkFriendly from 'remark-cjk-friendly';

const processor = unified().use(remarkCjkFriendly).freeze();
const extensions = processor.data().toMarkdownExtensions ?? [];
const handlers = {};

for (const extension of extensions) {
  for (const [name, handler] of Object.entries(extension?.handlers ?? {})) {
    handlers[name] = {
      attention: typeof handler?.attention === 'function' ? 'function' : 'missing',
      type: typeof handler,
    };
  }
}

console.log(JSON.stringify({ handlers }));
`;

type RootPackageJson = {
  dependencies?: Record<string, string>;
  devDependencies?: Record<string, string>;
};

type WorkspaceConfig = {
  dedupePeerDependents?: boolean;
  lockfile?: boolean;
  overrides?: Record<string, string>;
  resolutionMode?: string;
};

type PackageManifest = {
  version?: string;
};

type ProbeHandler = {
  attention: string;
  type: string;
};

const readJsonFile = async <T>(file: string): Promise<T> =>
  JSON.parse(await readFile(file, 'utf8')) as T;

const rootRange = (packageJson: RootPackageJson, name: string): string => {
  const range = packageJson.dependencies?.[name] ?? packageJson.devDependencies?.[name];

  if (!range) throw new Error(`root package.json does not declare "${name}"`);

  return range;
};

const run = (
  command: string,
  args: string[],
  options: { cwd: string; env: NodeJS.ProcessEnv },
): { stderr: string; stdout: string } => {
  const result = spawnSync(command, args, {
    ...options,
    encoding: 'utf8',
    maxBuffer: 10 * 1024 * 1024,
  });

  if (result.error) throw result.error;

  const stdout = result.stdout ?? '';
  const stderr = result.stderr ?? '';

  if (result.status !== 0) {
    throw new Error(
      `\`${command} ${args.join(' ')}\` exited with status ${result.status}\n${stdout}\n${stderr}`,
    );
  }

  return { stderr, stdout };
};

describe('desktop Markdown pnpm resolution', () => {
  it('resolves remark-cjk-friendly 2.3.4 with a nested mdast 2.2 and freezes the CJK plugin', async () => {
    const rootPackageJson = await readJsonFile<RootPackageJson>(
      path.join(REPO_ROOT, 'package.json'),
    );
    const rootWorkspace = parseYaml(
      await readFile(path.join(REPO_ROOT, 'pnpm-workspace.yaml'), 'utf8'),
    ) as WorkspaceConfig;

    if (!rootWorkspace.overrides) throw new Error('pnpm-workspace.yaml has no overrides block');

    const fixtureDir = await mkdtemp(path.join(tmpdir(), 'lobehub-f009-markdown-resolution-'));

    try {
      await writeFile(
        path.join(fixtureDir, 'package.json'),
        JSON.stringify(
          {
            dependencies: {
              'mdast-util-to-markdown': rootRange(rootPackageJson, 'mdast-util-to-markdown'),
              'remark-cjk-friendly': rootRange(rootPackageJson, 'remark-cjk-friendly'),
              'unified': rootRange(rootPackageJson, 'unified'),
            },
            name: 'f009-markdown-resolution-fixture',
            private: true,
            version: '0.0.0',
          },
          null,
          2,
        ),
      );
      await writeFile(
        path.join(fixtureDir, 'pnpm-workspace.yaml'),
        stringifyYaml({
          dedupePeerDependents: rootWorkspace.dedupePeerDependents,
          ignoreWorkspaceRootCheck: true,
          lockfile: rootWorkspace.lockfile ?? false,
          overrides: rootWorkspace.overrides,
          resolutionMode: rootWorkspace.resolutionMode,
        }),
      );

      const installEnv: NodeJS.ProcessEnv = {
        ...process.env,
        PNPM_HOME: path.join(fixtureDir, '.pnpm-home'),
      };
      const pnpmProbe = spawnSync('pnpm', ['--version'], {
        cwd: fixtureDir,
        encoding: 'utf8',
        env: installEnv,
        maxBuffer: 10 * 1024 * 1024,
      });
      const command = pnpmProbe.status === 0 ? 'pnpm' : 'npx';
      const prefix = pnpmProbe.status === 0 ? [] : ['--yes', 'pnpm@12.4.1'];

      run(command, [...prefix, 'install', '--node-linker=hoisted', '--ignore-scripts'], {
        cwd: fixtureDir,
        env: installEnv,
      });

      const probePath = path.join(fixtureDir, 'probe.mjs');
      await writeFile(probePath, PROBE_SCRIPT);

      const probe = spawnSync(process.execPath, [probePath], {
        cwd: fixtureDir,
        encoding: 'utf8',
        env: { ...installEnv, NODE_PATH: '' },
        maxBuffer: 10 * 1024 * 1024,
      });

      if (probe.error) throw probe.error;
      if (probe.status !== 0) {
        throw new Error(
          `unified().use(remarkCjkFriendly).freeze() failed:\n${probe.stderr || probe.stdout}`,
        );
      }

      const { handlers } = JSON.parse(probe.stdout.trim().split('\n').at(-1) ?? '{}') as {
        handlers?: Record<string, ProbeHandler>;
      };

      for (const name of ['root', 'paragraph', 'heading', 'emphasis', 'strong']) {
        expect(handlers?.[name]?.type, `CJK handler ${name}`).toBe('function');
      }
      expect(handlers?.emphasis?.attention).toBe('function');
      expect(handlers?.strong?.attention).toBe('function');

      const packageVersion = async (relativePath: string): Promise<string> => {
        const manifest = await readJsonFile<PackageManifest>(
          path.join(fixtureDir, 'node_modules', relativePath, 'package.json'),
        );

        return manifest.version ?? '';
      };

      expect(await packageVersion('mdast-util-to-markdown')).toBe('2.1.2');
      expect(await packageVersion('remark-cjk-friendly')).toBe('2.3.4');
      expect(await packageVersion('mdast-util-to-markdown-cjk-friendly')).toBe('1.0.2');

      const nestedMdast = await packageVersion(
        'mdast-util-to-markdown-cjk-friendly/node_modules/mdast-util-to-markdown',
      );
      const [major, minor] = nestedMdast.split('.').map(Number);
      expect(major).toBe(2);
      expect(minor).toBeGreaterThanOrEqual(2);
    } finally {
      await rm(fixtureDir, { force: true, recursive: true });
    }
  }, 180_000);
});
