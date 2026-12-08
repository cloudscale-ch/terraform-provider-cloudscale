package cloudscale

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"testing"

	"github.com/cloudscale-ch/cloudscale-go-sdk/v10"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/acctest"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

func TestAccCloudscaleRouterExtraRoute_Basic(t *testing.T) {
	var router cloudscale.Router
	var network cloudscale.Network
	var subnet cloudscale.Subnet
	var iface cloudscale.RouterInterface
	var afterCreate, afterReplace, afterNextHopChange cloudscale.RouterExtraRoute

	rInt := acctest.RandInt()
	resourceName := "cloudscale_router_extra_route.basic"
	routerName := "cloudscale_router.basic"
	dataSourceName := "data.cloudscale_router.basic"

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { testAccPreCheck(t) },
		Providers:    testAccProviders,
		CheckDestroy: testAccCheckCloudscaleRouterExtraRouteDestroy,
		Steps: []resource.TestStep{
			{
				Config: routerExtraRouteConfig_basic(rInt, "10.10.10.0/24", "192.168.99.1"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckCloudscaleNetworkExists("cloudscale_network.basic", &network),
					testAccCheckCloudscaleSubnetExists("cloudscale_subnet.basic", &subnet),
					testAccCheckCloudscaleRouterExists(routerName, &router),
					testAccCheckCloudscaleInterfaceExists("cloudscale_interface.basic", &iface),
					testAccCheckCloudscaleRouterExtraRouteExists(resourceName, &afterCreate),
					resource.TestCheckResourceAttrPtr(
						resourceName, "id", &afterCreate.UUID),
					resource.TestCheckResourceAttrPtr(
						resourceName, "href", &afterCreate.HREF),
					resource.TestCheckResourceAttr(
						resourceName, "destination", "10.10.10.0/24"),
					resource.TestCheckResourceAttr(
						resourceName, "next_hop", "192.168.99.1"),
					resource.TestCheckResourceAttrPair(
						resourceName, "router_uuid", routerName, "id"),
					// The router was created before the route, so its state has no routes yet;
					// the refresh after this step picks the route up (asserted in the next step).
					resource.TestCheckResourceAttr(
						routerName, "extra_routes.#", "0"),
					resource.TestCheckResourceAttr(
						dataSourceName, "extra_routes.#", "1"),
					resource.TestCheckResourceAttrPair(
						dataSourceName, "extra_routes.0.uuid", resourceName, "id"),
					resource.TestCheckResourceAttrPair(
						dataSourceName, "extra_routes.0.href", resourceName, "href"),
					resource.TestCheckResourceAttr(
						dataSourceName, "extra_routes.0.destination", "10.10.10.0/24"),
					resource.TestCheckResourceAttr(
						dataSourceName, "extra_routes.0.next_hop", "192.168.99.1"),
				),
			},
			{
				// Same config. The refresh at the end of the previous step updated the
				// router in state, so it now lists the route.
				Config: routerExtraRouteConfig_basic(rInt, "10.10.10.0/24", "192.168.99.1"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(
						routerName, "extra_routes.#", "1"),
					resource.TestCheckResourceAttrPair(
						routerName, "extra_routes.0.uuid", resourceName, "id"),
					resource.TestCheckResourceAttrPair(
						routerName, "extra_routes.0.href", resourceName, "href"),
					resource.TestCheckResourceAttr(
						routerName, "extra_routes.0.destination", "10.10.10.0/24"),
					resource.TestCheckResourceAttr(
						routerName, "extra_routes.0.next_hop", "192.168.99.1"),
				),
			},
			{
				// destination and next_hop are ForceNew: changing one replaces the route.
				Config: routerExtraRouteConfig_basic(rInt, "10.20.20.0/24", "192.168.99.1"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckCloudscaleRouterExtraRouteExists(resourceName, &afterReplace),
					resource.TestCheckResourceAttrPtr(
						resourceName, "id", &afterReplace.UUID),
					resource.TestCheckResourceAttr(
						resourceName, "destination", "10.20.20.0/24"),
					resource.TestCheckResourceAttr(
						resourceName, "next_hop", "192.168.99.1"),
					testAccCheckRouterExtraRouteIsSame(&afterCreate, &afterReplace, false),
					testAccCheckRouterExtraRoutesAre(&router, &afterReplace),
				),
			},
			{
				// Changing only next_hop also replaces the route.
				Config: routerExtraRouteConfig_basic(rInt, "10.20.20.0/24", "192.168.99.2"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckCloudscaleRouterExtraRouteExists(resourceName, &afterNextHopChange),
					resource.TestCheckResourceAttrPtr(
						resourceName, "id", &afterNextHopChange.UUID),
					resource.TestCheckResourceAttr(
						resourceName, "destination", "10.20.20.0/24"),
					resource.TestCheckResourceAttr(
						resourceName, "next_hop", "192.168.99.2"),
					testAccCheckRouterExtraRouteIsSame(&afterReplace, &afterNextHopChange, false),
					testAccCheckRouterExtraRoutesAre(&router, &afterNextHopChange),
				),
			},
			{
				// Without the route resource, Delete must remove it while the router stays.
				// Checked against the API: router state still lists the route until the
				// refresh after this step.
				Config: routerExtraRouteConfig_withoutRoute(rInt),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckCloudscaleRouterExists(routerName, &router),
					testAccCheckRouterExtraRoutesAre(&router),
				),
			},
		},
	})
}

func TestAccCloudscaleRouterExtraRoute_import_basic(t *testing.T) {
	var router cloudscale.Router
	var afterCreate cloudscale.RouterExtraRoute

	rInt := acctest.RandInt()
	resourceName := "cloudscale_router_extra_route.basic"

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     func() { testAccPreCheck(t) },
		Providers:    testAccProviders,
		CheckDestroy: testAccCheckCloudscaleRouterExtraRouteDestroy,
		Steps: []resource.TestStep{
			{
				Config: routerExtraRouteConfig_basic(rInt, "10.10.10.0/24", "192.168.99.1"),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckCloudscaleRouterExists("cloudscale_router.basic", &router),
					testAccCheckCloudscaleRouterExtraRouteExists(resourceName, &afterCreate),
					resource.TestCheckResourceAttrPtr(
						resourceName, "id", &afterCreate.UUID),
					resource.TestCheckResourceAttr(
						resourceName, "destination", "10.10.10.0/24"),
					resource.TestCheckResourceAttr(
						resourceName, "next_hop", "192.168.99.1"),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: func(state *terraform.State) (string, error) {
					return fmt.Sprintf("%s.%s", router.UUID, afterCreate.UUID), nil
				},
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: false,
				ImportStateId:     "does-not-exist",
				ExpectError:       regexp.MustCompile(`invalid import id "does-not-exist". Expecting {router_uuid}.{extra_route_uuid}`),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: false,
				ImportStateIdFunc: func(state *terraform.State) (string, error) {
					return fmt.Sprintf("%s.38632c78-8cbd-4f66-b7d8-43d359aaac87", router.UUID), nil
				},
				ExpectError: regexp.MustCompile(`Cannot import non-existent remote object`),
			},
		},
	})
}

func testAccCheckRouterExtraRouteIsSame(
	before, after *cloudscale.RouterExtraRoute,
	expectSame bool) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		if before == after {
			return fmt.Errorf("passed the same instance twice, address is equal=%p", before)
		}
		isSame := before.UUID == after.UUID
		if isSame != expectSame {
			return fmt.Errorf("unexpected RouterExtraRoute IDs got=%s, expected=%s, isSame=%t, expectSame=%t",
				after.UUID, before.UUID, isSame, expectSame)
		}
		return nil
	}
}

// testAccCheckRouterExtraRoutesAre asserts, against the API, that the router has
// exactly the given extra routes. Router state is only refreshed after a step's
// checks have run, so checking router.extra_routes in state would see the previous
// step's routes.
func testAccCheckRouterExtraRoutesAre(router *cloudscale.Router, expected ...*cloudscale.RouterExtraRoute) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		client := testAccProvider.Meta().(*cloudscale.Client)
		current, err := client.Routers.Get(context.Background(), router.UUID)
		if err != nil {
			return err
		}
		if len(current.ExtraRoutes) != len(expected) {
			return fmt.Errorf("router %s has %d extra routes %v, expected %d",
				router.UUID, len(current.ExtraRoutes), current.ExtraRoutes, len(expected))
		}
		for _, want := range expected {
			found := false
			for i := range current.ExtraRoutes {
				if current.ExtraRoutes[i].UUID == want.UUID {
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("extra route %s not found on router %s: %v",
					want.UUID, router.UUID, current.ExtraRoutes)
			}
		}
		return nil
	}
}

func testAccCheckCloudscaleRouterExtraRouteExists(n string, extraRoute *cloudscale.RouterExtraRoute) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[n]
		if !ok {
			return fmt.Errorf("not found: %s", n)
		}

		if rs.Primary.ID == "" {
			return errors.New("no router extra route ID is set")
		}

		client := testAccProvider.Meta().(*cloudscale.Client)

		routerID := rs.Primary.Attributes["router_uuid"]
		router, err := client.Routers.Get(context.Background(), routerID)
		if err != nil {
			return err
		}

		for i := range router.ExtraRoutes {
			if router.ExtraRoutes[i].UUID == rs.Primary.ID {
				*extraRoute = router.ExtraRoutes[i]
				return nil
			}
		}

		return fmt.Errorf("extra route %s not found on router %s", rs.Primary.ID, routerID)
	}
}

func testAccCheckCloudscaleRouterExtraRouteDestroy(s *terraform.State) error {
	client := testAccProvider.Meta().(*cloudscale.Client)

	for _, rs := range s.RootModule().Resources {
		if rs.Type != "cloudscale_router_extra_route" {
			continue
		}

		routerID := rs.Primary.Attributes["router_uuid"]
		router, err := client.Routers.Get(context.Background(), routerID)
		if err != nil {
			// Parent router is gone -> extra route is gone too.
			if cerr, ok := errors.AsType[*cloudscale.ErrorResponse](err); ok && cerr.StatusCode == http.StatusNotFound {
				continue
			}
			return fmt.Errorf("error retrieving router %s: %s", routerID, err)
		}

		for i := range router.ExtraRoutes {
			if router.ExtraRoutes[i].UUID == rs.Primary.ID {
				return fmt.Errorf("extra route %s still exists on router %s", rs.Primary.ID, routerID)
			}
		}
	}

	return nil
}

func routerExtraRouteConfig_base(rInt int) string {
	return fmt.Sprintf(`
resource "cloudscale_network" "basic" {
  name                    = "terraform-%d"
  zone_slug               = "rma1"
  auto_create_ipv4_subnet = false
}

resource "cloudscale_subnet" "basic" {
  cidr         = "192.168.99.0/24"
  network_uuid = cloudscale_network.basic.id
}

resource "cloudscale_router" "basic" {
  name             = "terraform-%d"
  zone_slug        = "rma1"
  internet_gateway = true
}

resource "cloudscale_interface" "basic" {
  router_uuid  = cloudscale_router.basic.id
  network_uuid = cloudscale_network.basic.id

  addresses {
    subnet_uuid = cloudscale_subnet.basic.id
    address     = "192.168.99.10"
  }
}
`, rInt, rInt)
}

func routerExtraRouteConfig_withoutRoute(rInt int) string {
	return routerExtraRouteConfig_base(rInt)
}

func routerExtraRouteConfig_basic(rInt int, destination, nextHop string) string {
	return routerExtraRouteConfig_base(rInt) + fmt.Sprintf(`
resource "cloudscale_router_extra_route" "basic" {
  depends_on = [cloudscale_interface.basic]

  router_uuid = cloudscale_router.basic.id
  destination = "%s"
  next_hop    = "%s"
}

data "cloudscale_router" "basic" {
  depends_on = [cloudscale_router_extra_route.basic]

  id = cloudscale_router.basic.id
}
`, destination, nextHop)
}
