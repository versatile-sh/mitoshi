import { org, repoBlob, repoUrl } from '@/lib/shared';
import type { Messages } from '@/messages/en';
import { docRoutes } from '../../src/nav';

type Columns = Omit<Messages['footer'], 'license'>;

/** Where each link of the footer leads. The addresses of one column differ, because the footer tells its links apart by them. */
export const footerLinks: { [Column in keyof Columns]: Record<keyof Columns[Column]['links'], string> } = {
  product: {
    portal: docRoutes.portal,
    failures: docRoutes.diagnosis,
    tests: docRoutes.tests,
    tuning: `${docRoutes.tuning}#`,
    cost: docRoutes.cost,
    alerts: docRoutes.alerting,
    integrations: docRoutes.integrations,
  },
  docs: { what: docRoutes.what, start: docRoutes.quickStart, faq: docRoutes.faq, config: docRoutes.config, api: docRoutes.api, agents: docRoutes.agents, blog: '/blog' },
  deploy: { methods: docRoutes.deploy, team: docRoutes.teamServer, upgrade: docRoutes.upgrade, backup: docRoutes.backup, releases: docRoutes.releases },
  security: { enterprise: docRoutes.enterprise, model: docRoutes.securityModel, signIn: docRoutes.identity, verify: docRoutes.verify, report: `${repoBlob}SECURITY.md` },
  versatile: { site: org.url, source: repoUrl, vxc: 'https://vxc.versatile.sh', all: org.github },
};
