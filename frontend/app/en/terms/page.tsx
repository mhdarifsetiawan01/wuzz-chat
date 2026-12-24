import type { Metadata } from 'next'
import LegalPage from '../../_legal/LegalPage'
import { SUPPORT_EMAIL } from '@/lib/legal'

export const metadata: Metadata = {
  title: 'Terms of Service — Wuzz Chat',
  description: 'Rules for using Wuzz Chat, including prohibited content and how reporting works.',
}

export default function TermsPageEn() {
  return (
    <LegalPage title="Terms of Service" slug="terms" lang="en">
      <p>By creating an account or using Wuzz Chat, you agree to these terms. If you do not agree, please do not use the service.</p>

      <h2>1. Account</h2>
      <ul>
        <li>You are at least 13 years old (or the minimum age required in your country) and provide accurate information.</li>
        <li>You are responsible for keeping your password confidential and for all activity under your account.</li>
        <li>Each account is limited to a maximum of 2 active devices.</li>
      </ul>

      <h2>2. Prohibited content and behavior</h2>
      <p>You may not send or share content that:</p>
      <ul>
        <li>harasses, threatens, bullies, or promotes hate speech;</li>
        <li>sexually exploits or abuses children (see <a href="/en/child-safety">Child Safety Standards</a>);</li>
        <li>contains sexually explicit material, child exploitation, or extreme violence;</li>
        <li>involves fraud, spam, impersonation, or intellectual property infringement;</li>
        <li>violates the law or disrupts the security and performance of the service (hacking, mass automation, etc.);</li>
        <li>manipulates games or leaderboards (for example using scripts or exploits to falsify completion times), or uses a username that violates the rules above on the public leaderboard.</li>
      </ul>

      <h2>3. Reporting and blocking</h2>
      <p>
        Any user can <strong>report</strong> messages, posts, comments, groups, or users through the in-app menu, and{' '}
        <strong>block</strong> other users. We review reports and may remove content, restrict or suspend violating
        accounts, or remove accounts from the public leaderboard without prior notice, especially for severe violations.
        We cannot read E2EE direct messages; reviews rely only on evidence submitted by the reporter.
      </p>

      <h2>4. Encryption keys</h2>
      <p>
        E2EE keys are stored on your device. You are responsible for transferring them (using the QR transfer feature)
        before switching devices or uninstalling the app. Resetting keys makes older direct messages unreadable.
      </p>

      <h2>5. Your content</h2>
      <p>
        You retain ownership of your content. You grant us a limited license to store, process, and display it to your
        chosen recipients, as well as to the AI Memory service for forum topics in groups participating in the limited
        trial of that feature, as described in our <a href="/en/privacy">Privacy Policy</a>.
      </p>

      <h2>5a. Stars, paid groups, and Group Live Streaming</h2>
      <p>This section applies where Stars or Group Live Streaming features are available for your account.</p>
      <ul>
        <li><strong>What Stars are:</strong> Stars are digital units inside WuzzChat used to pay for paid group access, Group Live Streaming tickets and Gifts, and extra stream pause slots. Stars <strong>can only be spent inside WuzzChat</strong>: they cannot be transferred to other users, exchanged for cash, or withdrawn, and have no value outside the app.</li>
        <li><strong>Purchases:</strong> Stars are purchased in the Android app through Google Play. Prices are displayed by Google Play before payment, and purchases are subject to Google Play&rsquo;s terms. Stars are credited to your balance once the purchase is verified and payment is completed; pending payments on Google Play do not add to your balance yet.</li>
        <li><strong>Google Play refunds:</strong> refunds for Star purchases are requested through Google Play and follow Google&rsquo;s refund policies. If Google cancels or refunds a purchase, we deduct the Stars from that purchase. If those Stars have already been spent, the shortfall is recorded as <strong>Star debt</strong>; while you have Star debt, you cannot pay for paid group access, and subsequent Star purchases are applied toward settling the debt first.</li>
        <li><strong>Paid groups:</strong> only approved creator partners can set a private group as paid and choose its price. Payment is a <strong>one-time</strong> fee granting access for as long as you remain a member. If you leave or are removed from the group, rejoining requires paying again. Paid group content is the responsibility of the creator and its members and remains subject to the content rules in section 2.</li>
        <li><strong>Star refunds for paid group access:</strong> we refund Stars to your balance if, <strong>within 7 days of your payment</strong>, (a) the group is deleted, (b) you are removed by a group admin for reasons other than rule violations, or (c) group access does not function. Contact us via the email below with the group name and payment time; we review every request. Outside these cases, paid group access payments are non-refundable.</li>
        <li><strong>Group Live Streaming:</strong> accessible only to active members of the relevant group. For paid sessions, tickets are paid once per session and remain valid if the Host temporarily pauses and resumes the same session; scheduling resumption or ending a paused session is determined solely by the Host. The Host and moderation team may mute, remove participants, or forcibly end streams that violate the content rules in section 2.</li>
        <li><strong>Creator partners:</strong> Stars spent on paid groups or Live Streams do not become an in-app cash balance for creators. Revenue sharing for creator partners is governed by separate terms or agreements and paid outside the app; there is no withdrawal or payout feature in the app. We may revoke creator partner status, in which case their paid groups and paid streams stop accepting payments.</li>
        <li><strong>Abuse:</strong> we may cancel Stars obtained through system errors, fraud, or unauthorized purchases, and suspend involved accounts.</li>
        <li><strong>Deleted or closed accounts:</strong> any remaining Star balance is forfeited and cannot be refunded or cashed out. Star transaction records are retained as described in our <a href="/en/privacy">Privacy Policy</a>.</li>
        <li><strong>Feature changes:</strong> we may change Star package prices, minimum and maximum group prices, or discontinue the Stars feature with notice in the app. If Stars are discontinued, we will inform users how remaining balances will be handled.</li>
      </ul>

      <h2>6. Service provided &ldquo;as is&rdquo;</h2>
      <p>
        The service is provided &ldquo;as is&rdquo; during beta. We strive to keep it running reliably, but do not
        guarantee uninterrupted availability, and to the extent permitted by law we are not liable for indirect damages
        or data loss resulting from outages, key resets, or account deletion.
      </p>

      <h2>7. Termination</h2>
      <p>You may stop using the service anytime by <a href="/en/delete-account">deleting your account</a>. We may suspend or delete accounts that violate these terms.</p>

      <h2>8. Changes</h2>
      <p>These terms may be updated; continued use after changes take effect means you accept the updated terms.</p>

      <h2>9. Contact</h2>
      <p>Questions or moderation appeals: <a href={`mailto:${SUPPORT_EMAIL}`}>{SUPPORT_EMAIL}</a>.</p>
    </LegalPage>
  )
}
