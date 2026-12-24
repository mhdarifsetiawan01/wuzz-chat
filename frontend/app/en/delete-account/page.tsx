import type { Metadata } from 'next'
import LegalPage from '../../_legal/LegalPage'
import { SUPPORT_EMAIL } from '@/lib/legal'

export const metadata: Metadata = {
  title: 'Delete Account — WuzzChat',
  description: 'How to delete your WuzzChat account and personal data.',
}

export default function DeleteAccountPageEn() {
  return (
    <LegalPage title="Delete WuzzChat Account" slug="delete-account" lang="en">
      <p>You can delete your account and personal data at any time. Deletion is <strong>permanent and cannot be undone</strong>.</p>

      <h2>Option 1: inside the app (fastest)</h2>
      <ol>
        <li>Open the WuzzChat app and sign in.</li>
        <li>Go to <strong>Settings → Delete Account</strong>.</li>
        <li>Read the warning, then confirm account ownership: select the same Google account if you sign in with Google, or enter your password if your account still uses a password.</li>
      </ol>

      <h2>Option 2: cannot open the app</h2>
      <p>
        Send an email to <a href={`mailto:${SUPPORT_EMAIL}?subject=Account%20Deletion%20Request`}>{SUPPORT_EMAIL}</a>{' '}
        with the subject &ldquo;Account Deletion Request&rdquo; and include your username. To verify ownership, we may
        ask you to confirm from the account itself. Requests are processed within a reasonable timeframe.
      </p>

      <h2>Data that is deleted</h2>
      <ul>
        <li>Profile (name, photo, bio, status), password, and public keys.</li>
        <li>Sessions, registered devices, and push notification tokens.</li>
        <li>Messages you sent (direct and group messages) and pins you created.</li>
        <li>Your posts, comments, and likes on the community Feed.</li>
        <li>Wuzz Grid game data: puzzle attempts, streak, settings, and public leaderboard moderation records. You are automatically removed from all leaderboards.</li>
        <li>Friends list, friend requests, and group memberships. If you are a group owner, ownership is transferred to another member (or the group is deleted if you are the only member).</li>
      </ul>

      <h2>Data that may persist temporarily</h2>
      <ul>
        <li>Encrypted (E2EE) messages already stored on recipients&rsquo; devices, as they are outside our control.</li>
        <li>Media files awaiting automatic deletion (typically deleted in less than one day).</li>
        <li>Technical disaster-recovery backups (following their rotation cycle) and moderation report records as needed for safety.</li>
      </ul>

      <h2>Stars and transactions</h2>
      <ul>
        <li><strong>Any remaining Star balance is forfeited</strong> when you delete your account, because Stars are tied to your account and cannot be transferred or cashed out. The app displays your balance and asks for confirmation before deleting your account. Please spend your balance first if you still wish to use it.</li>
        <li>Star transaction records (Star ledger, Google Play purchase data, paid group access records, Star debt, and Stars received by creator partners) <strong>are retained for up to 10 years</strong> after account deletion to comply with statutory tax record-keeping obligations, linked only to an internal account ID without your name or profile, and then deleted.</li>
        <li>Refunds for Star purchases are requested through Google Play, not through account deletion.</li>
      </ul>
      <p>See also our <a href="/en/privacy">Privacy Policy</a>.</p>
    </LegalPage>
  )
}
