// Package v1alpha1 define el recurso ZekSecret.
// +kubebuilder:object:generate=true
// +groupName=zek.dgtovar24.github.io
package v1alpha1

import (
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// GroupVersion identifica esta versión de la API.
var GroupVersion = schema.GroupVersion{Group: "zek.dgtovar24.github.io", Version: "v1alpha1"}

// AddToScheme registra los tipos.
func AddToScheme(s *runtime.Scheme) error {
	s.AddKnownTypes(GroupVersion, &ZekSecret{}, &ZekSecretList{})
	metav1.AddToGroupVersion(s, GroupVersion)
	return nil
}

// ZekSecret mantiene un Secret con los secretos de un entorno de Zek. El
// operador los descifra dentro del clúster: el servidor de Zek nunca los ve.
// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Namespaced,shortName=zks
// +kubebuilder:printcolumn:name="Entorno",type=string,JSONPath=`.status.environment`
// +kubebuilder:printcolumn:name="Claves",type=integer,JSONPath=`.status.keys`
// +kubebuilder:printcolumn:name="Listo",type=string,JSONPath=`.status.conditions[?(@.type=="Ready")].status`
// +kubebuilder:printcolumn:name="Motivo",type=string,JSONPath=`.status.conditions[?(@.type=="Ready")].reason`
// +kubebuilder:printcolumn:name="Cambió",type=date,JSONPath=`.status.lastChange`
type ZekSecret struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec ZekSecretSpec `json:"spec"`
	// +optional
	Status ZekSecretStatus `json:"status,omitempty"`
}

// ZekSecretSpec dice de dónde salen los secretos y dónde se dejan.
// +kubebuilder:validation:XValidation:rule="self.target == oldSelf.target",message="target no se puede cambiar: borra el ZekSecret y crea otro"
type ZekSecretSpec struct {
	// Nombre de un Secret de este mismo espacio de nombres con las claves
	// «server» (https://zek.ejemplo.com), «token» (el Service Token) y, si el
	// servidor usa una autoridad propia, «ca.crt». La dirección va junto al
	// token para que nadie pueda enviarlo a otro sitio cambiando este recurso.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=253
	CredentialsSecret string `json:"credentialsSecret"`

	// Secret que mantiene el operador.
	// +kubebuilder:default={}
	// +optional
	Target Target `json:"target"`

	// Secretos que se copian. Vacío: todos, con el nombre que tienen en Zek.
	// +kubebuilder:validation:MaxItems=500
	// +listType=atomic
	// +optional
	Keys []Key `json:"keys,omitempty"`

	// Cada cuánto se pregunta a Zek si hay cambios.
	// +kubebuilder:default="1m"
	// +kubebuilder:validation:XValidation:rule="duration(self) >= duration('10s') && duration(self) <= duration('24h')",message="refreshInterval debe estar entre 10s y 24h"
	// +optional
	RefreshInterval metav1.Duration `json:"refreshInterval,omitempty"`

	// Cargas de este espacio de nombres que se reinician cuando cambia algún
	// valor. Necesita los permisos de deploy/kubernetes/restart.yaml.
	// +kubebuilder:validation:MaxItems=50
	// +listType=atomic
	// +optional
	Restart []Workload `json:"restart,omitempty"`
}

// Target es el Secret de destino.
type Target struct {
	// Nombre del Secret. Por defecto, el del ZekSecret.
	// +kubebuilder:validation:MaxLength=253
	// +optional
	Name string `json:"name,omitempty"`

	// Tipo del Secret. No se admiten los que Kubernetes usa para dar permisos.
	// +kubebuilder:default=Opaque
	// +kubebuilder:validation:Enum=Opaque;kubernetes.io/tls;kubernetes.io/dockerconfigjson;kubernetes.io/basic-auth;kubernetes.io/ssh-auth
	// +optional
	Type corev1.SecretType `json:"type,omitempty"`
}

// Key elige un secreto de Zek.
type Key struct {
	// Nombre en Zek.
	// +kubebuilder:validation:MinLength=1
	Name string `json:"name"`
	// Nombre en el Secret. Por defecto, el mismo.
	// +optional
	As string `json:"as,omitempty"`
}

// Workload es una carga que se reinicia.
type Workload struct {
	// +kubebuilder:validation:Enum=Deployment;StatefulSet;DaemonSet
	Kind string `json:"kind"`
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=253
	Name string `json:"name"`
}

// Ready es la condición que resume el estado.
const Ready = "Ready"

// ZekSecretStatus es lo último que hizo el operador. No contiene nombres ni
// valores de secretos: quien lee este recurso puede no tener acceso al Secret.
type ZekSecretStatus struct {
	// +listType=map
	// +listMapKey=type
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`
	// Proyecto y entorno de Zek.
	// +optional
	Environment string `json:"environment,omitempty"`
	// Número de claves del Secret.
	// +optional
	Keys int32 `json:"keys"`
	// Cuándo cambió el contenido del Secret por última vez.
	// +kubebuilder:validation:Format=date-time
	// +optional
	LastChange string `json:"lastChange,omitempty"`
}

// ZekSecretList es una lista de ZekSecret.
// +kubebuilder:object:root=true
type ZekSecretList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ZekSecret `json:"items"`
}
