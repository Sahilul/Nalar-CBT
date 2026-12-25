using System;
using System.Threading;
using System.Windows.Forms;

namespace Nalar.Pengelola
{
    internal static class Program
    {
        [STAThread]
        private static void Main()
        {
            using (var satu = new Mutex(true, "NalarCBTPanel", out bool pertama))
            {
                Application.EnableVisualStyles();
                Application.SetCompatibleTextRenderingDefault(false);
                if (!pertama)
                {
                    MessageBox.Show("Pengelola Nalar CBT sudah terbuka.", "Nalar CBT", MessageBoxButtons.OK, MessageBoxIcon.Information);
                    return;
                }
                Application.Run(new Utama());
                GC.KeepAlive(satu);
            }
        }
    }
}
