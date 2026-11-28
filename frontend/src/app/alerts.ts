import Swal from 'sweetalert2';

const theme = { customClass: { popup: 'mejora-alert', confirmButton: 'mejora-alert-confirm', cancelButton: 'mejora-alert-cancel', title: 'mejora-alert-title' }, buttonsStyling: false, heightAuto: false };
export async function confirmAction(title: string, text: string, confirmButtonText = 'Confirm'): Promise<boolean> {
  const result = await Swal.fire({ ...theme, icon: 'question', title, text, showCancelButton: true, confirmButtonText, cancelButtonText: 'Cancel', reverseButtons: true, focusCancel: true });
  return result.isConfirmed;
}
export function notifySuccess(title: string, text: string) { return Swal.fire({ ...theme, icon: 'success', title, text, confirmButtonText: 'OK' }); }
export function notifyError(title: string, text: string) { return Swal.fire({ ...theme, icon: 'error', title, text, confirmButtonText: 'OK' }); }
export function alertOpen() { return Swal.isVisible(); }
