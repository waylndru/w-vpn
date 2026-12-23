using System.Runtime.InteropServices;

namespace WVpn.Core;

/// <summary>
/// Is there a graphics card? Without one (a virtual machine, a basic driver) Windows imitates it on the processor, and the
/// moving backdrop costs 2.5 times what the plain drawing in memory does.
/// </summary>
public static unsafe class Graphics
{
    [DllImport("dxgi.dll")]
    static extern int CreateDXGIFactory1(in Guid id, out nint factory);

    public static bool HasCard
    {
        get
        {
            nint factory = 0, card = 0;
            try
            {
                if (CreateDXGIFactory1(new Guid("770aae78-f26f-4dba-a829-253c83d1b387"), out factory) < 0) return false;
                // IDXGIFactory1::EnumAdapters1, the first: the one a window is drawn with
                if (((delegate* unmanaged<nint, uint, nint*, int>)Method(factory, 12))(factory, 0, &card) < 0) return false;
                var about = stackalloc byte[312]; // DXGI_ADAPTER_DESC1: the vendor at 256, the flags at 304
                if (((delegate* unmanaged<nint, byte*, int>)Method(card, 10))(card, about) < 0) return false;
                const uint microsoft = 0x1414, basic = 0x8c, software = 2;
                return !(*(uint*)(about + 256) == microsoft && *(uint*)(about + 260) == basic) && (*(uint*)(about + 304) & software) == 0;
            }
            catch (Exception e) when (e is DllNotFoundException or EntryPointNotFoundException) { return false; }
            finally
            {
                if (card != 0) ((delegate* unmanaged<nint, uint>)Method(card, 2))(card);
                if (factory != 0) ((delegate* unmanaged<nint, uint>)Method(factory, 2))(factory);
            }
        }
    }

    static nint Method(nint of, int n) => (*(nint**)of)[n];
}
