export const faq = {
  title: 'Before your first run.',
  lead: 'Check what changes in your workflow and where the data goes.',
  items: [
    {
      id: 'data',
      q: 'What data does it read?',
      a: 'In local mode, Mitoshi uses your token to read runs, jobs, steps, and job logs from GitHub. The team server uses a read-only GitHub App.',
    },
    {
      id: 'server',
      q: 'Do I need a team server?',
      a: 'No. You can run Mitoshi locally with the CLI. Deploy a server when you want a shared portal, sign-in and history for a team.',
    },
    {
      id: 'sampler',
      q: 'Do I need the sampler?',
      a: 'No. The GitHub API provides timings, shard balance, and trends. Add the sampler only to jobs where you need resource readings by step.',
    },
    {
      id: 'ai',
      q: 'Do I need an AI account?',
      a: 'No. You can inspect runs and logs without connecting an AI client. The MCP server and the fix prompt are there when you want an agent to read a run.',
    },
    {
      id: 'ghes',
      q: 'Does it work with GitHub Enterprise Server?',
      a: 'Yes. Point `--api-url` at your server’s API. The team server supports GitHub Enterprise Server too.',
    },
    { id: 'license', q: 'What does the MIT license cover?', a: 'It governs use and distribution of the software. You cover the infrastructure you use.' },
  ],
} as const;
