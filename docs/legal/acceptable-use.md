> **Draft for counsel, not in force.** The takedown process below is operational: it matches what
> platform staff can do today.

# Acceptable use policy

Author: Arshad Aiyoob · GitHub: [arshadaiyoob](https://github.com/arshadaiyoob)

NEXIQ puts content on screens in public places, so what you show is seen by people who didn't choose
to see it. You're responsible for your organization's content and for the people you invite.

## Don't

- show content that is illegal where the screen is, or that you don't have the rights to;
- show sexual content involving minors (reported to the authorities, always), or sexual content in
  public places;
- show content that incites violence or harasses or threatens people;
- impersonate others, or show misleading health, safety or emergency information;
- use NEXIQ to distribute malware, or attack NEXIQ, its customers or anyone else;
- probe, scan or load test NEXIQ without permission (see SECURITY.md for security research);
- resell or sublicense the service beyond your plan;
- get around plan limits, or share accounts.

## Reporting content

Anyone can report content on a NEXIQ screen or in the service to **abuse@nexiq.app**. Include where
you saw it (the venue, or the link) and why it breaks this policy or the law.

## Takedown process

1. **Acknowledge** the report within 1 business day. Illegal content involving minors or an imminent
   threat is handled at once, around the clock.
2. **Find the content.** In the platform console, open a **support session** into the organization;
   it's audited and visible to the organization. Identify the media, and the playlists and screens
   showing it.
3. **Act, in proportion:**
   - Ask the organization to remove it, with a deadline (48 hours for most things).
   - If they don't, or it's clearly illegal: remove the media (deleting it takes it off every screen
     at the next manifest update, within the propagation SLO), and suspend the organization if it
     keeps happening (**Suspend** in the platform console: members can't sign in, and screens keep
     their last content until it's removed).
   - Content involving minors: preserve it for the authorities (don't delete the bucket object until
     told to), report it (NCMEC or the local equivalent), and suspend the organization.
4. **Record** the report, the decision and the action. Tell the reporter and the organization what
   was done, unless the law forbids it.
5. **Appeals** go to legal@nexiq.app, and are decided by someone who wasn't involved.

Legal requests from authorities follow the same steps, with counsel reviewing each one.
