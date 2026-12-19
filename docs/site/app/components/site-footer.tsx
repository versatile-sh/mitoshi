import { Link } from '@/components/site-link';
import { Logo } from '@/components/logo';
import { docRoutes } from '../../src/nav';
import { org, repoBlob, repoUrl } from '@/lib/shared';

/** The foot of every page: the brand, the doc groups, the security pages and the source links. */
export function SiteFooter() {
  return (
    <footer className="site-footer">
      <div className="frame">
        <div className="footer-grid">
          <div className="footer-brand">
            <Logo />
            <p>見通し, visibility and foresight. Open-source CI observability for GitHub Actions, under the MIT license.</p>
          </div>
          <nav className="footer-col" aria-label="Docs">
            <h2>Docs</h2>
            <Link to={docRoutes.quickStart}>Quick start</Link>
            <Link to="/blog">Blog</Link>
            <Link to={docRoutes.sampler}>Add the sampler</Link>
            <Link to={docRoutes.portal}>The portal</Link>
            <Link to={docRoutes.config}>Configuration</Link>
            <Link to={docRoutes.api}>HTTP API</Link>
          </nav>
          <nav className="footer-col" aria-label="Deploy">
            <h2>Deploy</h2>
            <Link to={docRoutes.deploy}>Choose a method</Link>
            <Link to={docRoutes.teamServer}>Team server</Link>
            <a href={`${repoBlob}render.yaml`}>Render blueprint</a>
          </nav>
          <nav className="footer-col" aria-label="Security">
            <h2>Security</h2>
            <Link to={docRoutes.security}>Review security</Link>
            <Link to={docRoutes.securityModel}>Security model</Link>
            <Link to={docRoutes.verify}>Verify a release</Link>
            <a href={`${repoBlob}SECURITY.md`}>Report a vulnerability</a>
            <a href="/.well-known/security.txt">security.txt</a>
          </nav>
          <nav className="footer-col" aria-label="Source">
            <h2>Source</h2>
            <a href={repoUrl}>View source</a>
            <a href={`${repoUrl}/releases`}>Releases</a>
            <a href={`${repoBlob}LICENSE`}>MIT license</a>
          </nav>
        </div>
        <nav className="footer-more" aria-label="More from Versatile">
          <h2>More from Versatile</h2>
          <a href="https://vxc.versatile.sh">vxc: Go lint, format and test</a>
          <a href="https://github.com/versatile-sh/vxc">vxc on GitHub</a>
          <a href={org.url}>versatile.sh</a>
          <a href={org.github}>All repositories</a>
        </nav>
        <div className="footer-legal">
          <span>
            Built by <a href={org.url}>versatile.sh</a>
          </span>
          <span>Mitoshi is open source under the MIT license.</span>
        </div>
      </div>
    </footer>
  );
}
