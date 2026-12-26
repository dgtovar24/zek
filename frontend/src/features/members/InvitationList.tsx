import CloseRounded from '@mui/icons-material/CloseRounded';
import MailLockRounded from '@mui/icons-material/MailLockRounded';
import { List, ListItem, ListItemIcon, ListItemText, Typography } from '@mui/material';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { api, messageOf } from '../../api/client';
import { useInvitations, useOrgId } from '../../api/hooks';
import { dateTime } from '../../shared/lib/format';
import { IconAction } from '../../shared/ui/basics';
import { orgRoleNames, roleNames } from '../../shared/ui/roles';
import { notify } from '../../stores/ui';

/** Invitaciones sin aceptar. No aparece si no hay ninguna. */
export function InvitationList({ project }: { project?: string }) {
  const org = useOrgId();
  const client = useQueryClient();
  const { data } = useInvitations(org, project);
  const revoke = useMutation({
    mutationFn: (id: string) => api('DELETE', `/orgs/${org}/invitations/${id}${project ? `?project_id=${project}` : ''}`),
    onSuccess: () => notify('Invitación anulada: el enlace ya no sirve.'),
    onError: (e) => notify(messageOf(e), 'error'),
    onSettled: () => client.invalidateQueries({ queryKey: ['invitations', org] }),
  });
  if (!data?.length) return null;
  return (
    <section aria-label="Invitaciones pendientes">
      <Typography variant="h3" component="h2" sx={{ mt: 4, mb: 1 }}>Invitaciones sin aceptar</Typography>
      <List>
        {data.map((i) => (
          <ListItem key={i.id} disableGutters secondaryAction={<IconAction label={`Anular la invitación de ${i.username}`} icon={CloseRounded} disabled={revoke.isPending} onClick={() => revoke.mutate(i.id)} />}>
            <ListItemIcon><MailLockRounded /></ListItemIcon>
            <ListItemText primary={i.username} secondary={`${i.project_role ? roleNames[i.project_role] : orgRoleNames[i.org_role]}, caduca el ${dateTime(i.expires_at)}${i.invited_by ? `, invitó ${i.invited_by}` : ''}`} />
          </ListItem>
        ))}
      </List>
    </section>
  );
}
