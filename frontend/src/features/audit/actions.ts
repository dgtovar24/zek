/** Nombres legibles de los eventos, agrupados como se muestran en el filtro. */
export const groups: Record<string, Record<string, string>> = {
  Secretos: {
    SECRET_READ: 'Secretos leídos',
    SECRET_CREATED: 'Secreto creado',
    SECRET_UPDATED: 'Secreto actualizado',
    SECRET_DELETED: 'Secreto a la papelera',
    SECRET_RESTORED: 'Secreto restaurado',
    SECRET_PURGED: 'Secretos borrados para siempre',
    PERSONAL_VALUES_UPDATED: 'Valores personales cambiados',
    CHANGE_PROPOSED: 'Cambio propuesto',
    CHANGE_APPROVED: 'Cambio aprobado',
    CHANGE_REJECTED: 'Cambio rechazado',
    CHANGE_WITHDRAWN: 'Propuesta retirada',
  },
  'Equipo y claves': {
    INVITATION_CREATED: 'Invitación creada',
    INVITATION_REVOKED: 'Invitación anulada',
    INVITATION_ACCEPTED: 'Invitación aceptada',
    MEMBER_ADDED: 'Miembro añadido',
    MEMBER_UPDATED: 'Permisos cambiados',
    MEMBER_KEY_APPROVED: 'Clave aprobada',
    MEMBER_REVOKED: 'Acceso revocado',
    KEY_ROTATED: 'Clave rotada',
    TOKEN_CREATED: 'Service Token creado',
    TOKEN_REVOKED: 'Service Token revocado',
  },
  Proyectos: {
    PROJECT_CREATED: 'Proyecto creado',
    PROJECT_UPDATED: 'Proyecto actualizado',
    PROJECT_DELETED: 'Proyecto eliminado',
    ENVIRONMENT_CREATED: 'Entorno creado',
    ENVIRONMENT_UPDATED: 'Entorno actualizado',
    ENVIRONMENT_DELETED: 'Entorno eliminado',
  },
  Cuentas: {
    LOGIN: 'Inicio de sesión',
    LOGIN_FAILED: 'Inicio de sesión fallido',
    LOGOUT: 'Cierre de sesión',
    SESSION_REVOKED: 'Sesión revocada',
    PASSWORD_CHANGED: 'Contraseña cambiada',
    ACCOUNT_RECOVERED: 'Cuenta recuperada',
    RECOVERY_FAILED: 'Recuperación fallida',
    RECOVERY_KIT_REGENERATED: 'Recovery Kit regenerado',
    MFA_ENABLED: 'Segundo factor activado',
    MFA_DISABLED: 'Segundo factor desactivado',
  },
  Organización: {
    ORG_CREATED: 'Organización creada',
    ORG_UPDATED: 'Políticas cambiadas',
    ORG_MEMBER_ROLE_CHANGED: 'Rol de organización cambiado',
    ORG_MEMBER_REMOVED: 'Persona expulsada',
    AUDIT_EXPORTED: 'Auditoría exportada',
    QUORUM_CREATED: 'Quórum activado',
    QUORUM_DELETED: 'Quórum desactivado',
    QUORUM_COVERAGE_EXTENDED: 'Quórum ampliado',
    QUORUM_RECOVERY_REQUESTED: 'Recuperación solicitada',
    QUORUM_RECOVERY_APPROVED: 'Fragmento entregado',
    QUORUM_RECOVERY_CLOSED: 'Recuperación cerrada',
    QUORUM_MATERIAL_READ: 'Claves recuperadas',
  },
};

const names: Record<string, string> = Object.assign({}, ...Object.values(groups)) as Record<string, string>;
export const actionName = (a: string): string => names[a] ?? a;

const alarming = new Set(['LOGIN_FAILED', 'RECOVERY_FAILED', 'SECRET_DELETED', 'SECRET_PURGED', 'PROJECT_DELETED', 'ENVIRONMENT_DELETED', 'MEMBER_REVOKED', 'ORG_MEMBER_REMOVED', 'MFA_DISABLED', 'QUORUM_DELETED', 'QUORUM_MATERIAL_READ']);
export const isAlarming = (a: string): boolean => alarming.has(a);

export const sources: Record<string, string> = { web: 'Web', cli: 'CLI', token: 'Service Token', system: 'Sistema' };
