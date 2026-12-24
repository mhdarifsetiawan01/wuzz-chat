import type { Metadata } from 'next'
import LegalPage from '../../_legal/LegalPage'
import { SUPPORT_EMAIL } from '@/lib/legal'

export const metadata: Metadata = {
  title: 'Child Safety Standards — Wuzz Chat',
  description: 'Zero-tolerance policy against child sexual abuse and exploitation (CSAE), how to report, and child safety contact.',
}

export default function ChildSafetyPageEn() {
  return (
    <LegalPage title="Child Safety Standards" slug="child-safety" lang="en">
      <p>
        Wuzz Chat has zero tolerance for child sexual abuse and exploitation (CSAE), including child sexual abuse
        material (CSAM). This page explains our standards, how to report violations, and the actions we take.
      </p>

      <h2>1. Strictly prohibited</h2>
      <ul>
        <li>Creating, sharing, requesting, or storing child sexual abuse or exploitation material in any form (images, videos, audio, text, links).</li>
        <li>Grooming or manipulating children for sexual purposes, sextortion, or child trafficking.</li>
        <li>Sexualizing minors, including through illustrations or synthetic/generated content.</li>
        <li>Directing users to content or services that engage in any of the above.</li>
      </ul>
      <p>These severe violations result in immediate content removal and permanent account termination without prior warning.</p>

      <h2>2. Minimum age</h2>
      <p>
        Wuzz Chat is intended for users aged <strong>at least 13 years (or the minimum age required in your country)</strong> (see <a href="/en/terms">Terms of Service</a>).
        Accounts found to belong to children below this age will be deleted.
      </p>

      <h2>3. How to report</h2>
      <ul>
        <li>
          <strong>Inside the app:</strong> tap <em>Report</em> on a message, post, comment, or user profile, then select
          a reason (for example <em>Sexual content</em> or <em>Harassment or bullying</em>). You can also <em>Block</em>{' '}
          the user from their profile.
        </li>
        <li>
          <strong>By email:</strong> <a href={`mailto:${SUPPORT_EMAIL}?subject=Child%20Safety%20Report`}>{SUPPORT_EMAIL}</a>{' '}
          with the subject &ldquo;Child Safety Report&rdquo;. Include the reported user&rsquo;s username and, if
          available, screenshots or links.
        </li>
      </ul>
      <p>
        Direct messages are end-to-end encrypted, so we cannot read them. For direct messages, our review depends on the
        evidence you submit when reporting. Do not redistribute violating material; simply report it.
      </p>

      <h2>4. How we respond to reports</h2>
      <ul>
        <li>Child safety reports are reviewed with the highest priority.</li>
        <li>Violating content is removed and associated accounts are permanently terminated.</li>
        <li>Relevant evidence is preserved as necessary and, where CSAM or danger to a child is involved, reported to competent law enforcement authorities and relevant reporting agencies in accordance with applicable law.</li>
        <li>We cooperate with law enforcement following valid legal procedures.</li>
      </ul>

      <h2>5. Child safety contact</h2>
      <p>
        For inquiries, law enforcement requests, or urgent child safety reports:{' '}
        <a href={`mailto:${SUPPORT_EMAIL}?subject=Child%20Safety`}>{SUPPORT_EMAIL}</a>.
      </p>
      <p>If a child is in immediate danger, contact your local emergency services right away. In Indonesia, you can also reach the SAPA 129 child protection hotline (phone 129 / WhatsApp 08111-129-129).</p>
    </LegalPage>
  )
}
